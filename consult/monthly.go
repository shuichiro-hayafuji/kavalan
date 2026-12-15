package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"

	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MonthlyInput のCSVは照合専用。明細そのものを入出金に転記しない。
type MonthlyInput struct{ Version, CSV string }
type Observation struct {
	Date    string
	Amount  int64
	Origins []statement.Location `json:",omitempty"`
}

// RelatedDecision は請求回数が違う履歴での判断。Amount が0なら月1回としてまとめた履歴。
type RelatedDecision struct {
	Amount int64
	Choice string
}
type MonthlyCandidate struct {
	Hint                                         *SemiannualHint   `json:",omitempty"`
	Related                                      []RelatedDecision `json:",omitempty"`
	Key, Kind, Source, Merchant, First, Previous string
	History                                      []Observation
	Matches                                      []string
}
type MonthlyResult struct {
	Version, Start, End string
	Candidates          []MonthlyCandidate
	NeedsReview         []MonthlyCandidate
	Inspected, Ignored  int
}
type MonthlyPart struct {
	Category string
	Amount   int64
}
type MonthlyChoice struct {
	Pattern                      string
	HighMonth                    int
	HighTotal                    int64
	Parts                        []MonthlyPart `json:",omitempty"`
	Key, Choice, First, Category string
	Amount                       int64
	MonthsLater, PaymentDay      int
	Distinct                     bool
}
type MonthlyReview struct {
	Reuse        map[string]string
	OverlapToken string
	MonthlyInput
	Choices   []MonthlyChoice
	Decisions []Decision
}
type merchant struct{ Kind, Source, Name string }

func norm(v string) string { return strings.ToLower(strings.Join(strings.Fields(v), " ")) }
func (s Snapshot) Monthly(input MonthlyInput) (MonthlyResult, error) {
	return s.monthly(input, nil)
}

func (s Snapshot) monthly(input MonthlyInput, origins map[string][]statement.Location) (MonthlyResult, error) {
	var out MonthlyResult
	if s.Version != input.Version {
		return out, ErrStale
	}
	out.Version, out.Start, out.End = s.Version, s.since(), s.End
	if len(input.CSV) > 256*1024 || !utf8.ValidString(input.CSV) || strings.ContainsRune(input.CSV, 0) {
		return out, CSVProblem{1, "UTF-8とファイルサイズを確認してください"}
	}
	type item struct {
		Shop   merchant
		Date   string
		Amount int64
	}
	seen := map[string]item{}
	groups := map[merchant][]Observation{}
	add := func(id string, m merchant, o Observation, line int) error {
		if m.Kind == "bank" && (m.Name == "銀行出金" || statement.CardSettlement(m.Name)) {
			out.Ignored++
			return nil
		}
		record := item{m, o.Date, o.Amount}
		if prior, ok := seen[id]; ok {
			if prior != record {
				return CSVProblem{line, "同じ取引IDの内容が一致しません"}
			}
			out.Ignored++
			return nil
		}
		seen[id] = record
		if o.Date >= out.Start {
			out.Ignored++
			return nil
		}
		groups[m] = append(groups[m], o)
		out.Inspected++
		return nil
	}
	for _, f := range s.Facts {
		src, bank := strings.CutPrefix(s.Evidence[f.ID].Source, "bank/")
		if !bank || !strings.HasPrefix(f.ID, "csv/") || src == "" || f.Confidence != "confirmed" || f.Yen == nil || *f.Yen >= 0 || f.Date == "" {
			continue
		}
		if err := add(f.ID, merchant{"bank", src, f.Category}, Observation{Date: f.Date, Amount: -*f.Yen}, 1); err != nil {
			return out, err
		}
	}
	if input.CSV != "" {
		r := csv.NewReader(strings.NewReader(strings.TrimPrefix(input.CSV, "\ufeff")))
		header, err := r.Read()
		if err != nil || !slices.Equal(header, []string{"kind", "source", "id", "date", "merchant", "amount"}) {
			return out, CSVProblem{1, "分析用の列名と並び順を確認してください"}
		}
		for i := 0; ; i++ {
			row, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return out, CSVProblem{i + 2, "列数と引用符を確認してください"}
			}
			line, _ := r.FieldPos(0)
			if i >= 1000 {
				return out, CSVProblem{line, "1000行以内で選択してください"}
			}
			for j, v := range row {
				row[j] = strings.TrimSpace(v)
				if row[j] == "" || len(row[j]) > 256 {
					return out, CSVProblem{line, "空欄または長すぎる項目があります"}
				}
			}
			kind, src, id, date, name := row[0], row[1], row[2], row[3], row[4]
			if kind != "card" && kind != "bank" && kind != "wallet" {
				return out, CSVProblem{line, "個別の利用明細または銀行出金を指定してください"}
			}
			if _, e := time.Parse(time.DateOnly, date); e != nil {
				return out, CSVProblem{line, "日付が不正です"}
			}
			n, e := strconv.ParseInt(row[5], 10, 64)
			if e != nil || n < 1 || n > 999999999 {
				return out, CSVProblem{line, "利用額を正の円整数で指定してください"}
			}
			if err := add(sourceID(kind, src, id), merchant{kind, src, name}, Observation{Date: date, Amount: n, Origins: origins[id]}, line); err != nil {
				return out, err
			}
		}
	}
	for m, list := range groups {
		slices.SortStableFunc(list, func(a, b Observation) int { return strings.Compare(a.Date, b.Date) })
		byAmount := map[int64][]Observation{}
		unique := true
		for i, o := range list {
			if i > 0 && o.Date[:7] == list[i-1].Date[:7] {
				unique = false
			}
			byAmount[o.Amount] = append(byAmount[o.Amount], o)
		}
		// 同じ請求名で月に複数回の利用があれば、同額の系列だけを比較する。
		if unique {
			byAmount = map[int64][]Observation{0: list}
		}
		for value, events := range byAmount {
			if value != 0 && ambiguousMonthly(events, s.since()) {
				out.NeedsReview = append(out.NeedsReview, s.monthlyEvidence(m, value, events, ""))
				continue
			}
			c, ok := s.detect(m, value, events)
			if ok {
				out.Candidates = append(out.Candidates, c)
			}
		}
	}
	order := func(a, b MonthlyCandidate) int {
		return strings.Compare(a.Kind+"\x00"+a.Source+"\x00"+a.Merchant+"\x00"+a.Key, b.Kind+"\x00"+b.Source+"\x00"+b.Merchant+"\x00"+b.Key)
	}
	slices.SortFunc(out.Candidates, order)
	slices.SortFunc(out.NeedsReview, order)
	return out, nil
}

// 同額の利用が重なる月があり、直近の月とその前月に月額らしい間隔があれば本人の確認用に残す。
func ambiguousMonthly(events []Observation, since string) bool {
	if len(events) < 3 {
		return false
	}
	last, _ := time.Parse(time.DateOnly, events[len(events)-1].Date)
	start, _ := time.Parse(time.DateOnly, since)
	if last.Before(month(start).AddDate(0, -3, 0)) {
		return false
	}
	recent := last.Format("2006-01")
	previous := month(last).AddDate(0, -1, 0).Format("2006-01")
	duplicate, possible := false, false
	var prior []time.Time
	i := 0
	for j, o := range events {
		key := o.Date[:7]
		if j > 0 && key == events[j-1].Date[:7] {
			duplicate = true
		}
		if key != previous && key != recent {
			continue
		}
		date, _ := time.Parse(time.DateOnly, o.Date)
		if key == previous {
			prior = append(prior, date)
			continue
		}
		for i < len(prior) && date.Sub(prior[i]) > 38*24*time.Hour {
			i++
		}
		if i < len(prior) && date.Sub(prior[i]) >= 24*24*time.Hour {
			possible = true
		}
	}
	return duplicate && possible
}

func (s Snapshot) detect(m merchant, value int64, events []Observation) (MonthlyCandidate, bool) {
	var c MonthlyCandidate
	if len(events) < 2 {
		return c, false
	}
	last, _ := time.Parse(time.DateOnly, events[len(events)-1].Date)
	start, _ := time.Parse(time.DateOnly, s.since())
	if last.Before(month(start).AddDate(0, -3, 0)) {
		return c, false
	}
	// 同じ月に同額が複数あれば、どの利用が続いているか判定できない。
	for j := 1; j < len(events); j++ {
		if events[j].Date[:7] == events[j-1].Date[:7] {
			return c, false
		}
	}
	i := len(events) - 1
	for i > 0 {
		recent, _ := time.Parse(time.DateOnly, events[i].Date)
		prior, _ := time.Parse(time.DateOnly, events[i-1].Date)
		if !month(prior).AddDate(0, 1, 0).Equal(month(recent)) || recent.Sub(prior) < 24*24*time.Hour || recent.Sub(prior) > 38*24*time.Hour {
			break
		}
		i--
	}
	if len(events)-i < 2 {
		return c, false
	}
	history := events[i:]
	day := last.Day()
	// 月末の短い月から次の月に移る際は、直前の月末も確認する。
	prev, _ := time.Parse(time.DateOnly, history[len(history)-2].Date)
	if last.Equal(clamped(month(last), 31)) && prev.Equal(clamped(month(prev), 31)) {
		day = 31
	}
	first := month(last).AddDate(0, 1, 0)
	for clamped(first, day).Before(start) {
		first = first.AddDate(0, 1, 0)
	}
	return s.monthlyEvidence(m, value, history, clamped(first, day).Format(time.DateOnly)), true
}

func monthlyKey(m merchant, value int64) string {
	key, _ := json.Marshal([]any{m.Kind, m.Source, m.Name, value})
	return sum(key)
}

// 月1回は変動額もまとめ、複数回なら金額別に分ける。別のまとめ方での判断は本人の確認用に限る。
func (s Snapshot) relatedMonthly(m merchant, value int64, history []Observation) ([]RelatedDecision, map[string]bool) {
	if len(s.Schedule.Monthly) == 0 {
		return nil, nil
	}
	amounts := []int64{0}
	if value == 0 {
		amounts = nil
		for _, o := range history {
			amounts = append(amounts, o.Amount)
		}
		slices.Sort(amounts)
		amounts = slices.Compact(amounts)
	}
	var out []RelatedDecision
	linked := map[string]bool{}
	for _, amount := range amounts {
		key := monthlyKey(m, amount)
		if choice := s.Schedule.Monthly[key]; choice != "" {
			out = append(out, RelatedDecision{amount, choice})
			if choice == "continue" {
				linked["monthly-"+key] = true
			}
		}
	}
	return out, linked
}

func (s Snapshot) monthlyEvidence(m merchant, value int64, history []Observation, first string) MonthlyCandidate {
	latest := history[len(history)-1].Amount
	id := monthlyKey(m, value)
	c := MonthlyCandidate{Key: id, Kind: m.Kind, Source: m.Source, Merchant: m.Name, History: history, First: first, Previous: s.Schedule.Monthly[id]}
	if first != "" {
		c.Hint = semiannualHint(history)
	}
	related, linked := s.relatedMonthly(m, value, history)
	c.Related = related
	reused := map[string]bool{}
	for _, link := range s.Schedule.BundleLinks {
		base, _, _ := strings.Cut(link.Part, "-part-")
		if linked[base] || base == "monthly-"+id {
			reused[link.Rule] = true
		}
	}
	for _, r := range s.Schedule.Rules {
		if r.Yen >= 0 || r.Last != "" && r.Last < s.since() {
			continue
		}
		base, _, _ := strings.Cut(r.ID, "-part-")
		if reused[r.ID] || linked[base] || base == "monthly-"+id || norm(r.Category) == norm(m.Name) || (-r.Yen == latest && r.Card == m.Source) {
			c.Matches = append(c.Matches, "繰り返し　"+r.Category+"　"+r.Card+"　"+strconv.FormatInt(-r.Yen, 10)+"円")
		}
	}
	for _, f := range s.Facts {
		if managedID(f.ID) || f.Date < s.since() || f.Yen == nil || *f.Yen >= 0 || s.Evidence[f.ID].Included || norm(f.Category) != norm(m.Name) {
			continue
		}
		c.Matches = append(c.Matches, "予定　"+f.Date+"　"+f.Category+"　"+strconv.FormatInt(-*f.Yen, 10)+"円")
	}
	return c
}

// ReviewMonthly は同じ版の根拠を再評価し、継続を明示した項目だけを予定にする。
func (b *Book) ReviewMonthly(in MonthlyReview) (ScheduleReview, error) {
	s := b.Snapshot()
	analysis, e := s.Monthly(in.MonthlyInput)
	if e != nil {
		return ScheduleReview{}, e
	}
	index := map[string]MonthlyCandidate{}
	for _, c := range analysis.Candidates {
		index[c.Key] = c
	}
	req := ScheduleInput{sources: map[string]string{}, reuse: in.Reuse, overlapToken: in.OverlapToken, Version: in.Version, Decisions: in.Decisions, monthly: map[string]string{}}
	if len(in.Choices) == 0 || len(in.Choices) > 100 {
		return ScheduleReview{}, ErrSchedule
	}
	for _, d := range in.Choices {
		c, ok := index[d.Key]
		if !ok || req.monthly[d.Key] != "" || c.Previous == "continue" {
			return ScheduleReview{}, ErrSchedule
		}
		req.monthly[d.Key] = d.Choice
		switch d.Choice {
		case "once", "cancelled":
			if d.Pattern != "" || d.HighMonth != 0 || d.HighTotal != 0 || len(d.Parts) > 0 || d.Category != "" || d.Amount != 0 || d.First != "" || d.MonthsLater != 0 || d.PaymentDay != 0 || d.Distinct {
				return ScheduleReview{}, ErrSchedule
			}
		case "continue":
			if (c.Kind == "bank" || len(c.Matches) > 0) && !d.Distinct || d.Amount <= 0 || d.Amount > 999999999 || strings.TrimSpace(d.Category) == "" || d.First < analysis.Start || d.First > analysis.End {
				return ScheduleReview{}, ErrSchedule
			}
			byMonth, err := d.seasonalAmounts(c)
			if err != nil {
				return ScheduleReview{}, err
			}
			rule := Series{ByMonth: byMonth, ID: "monthly-" + c.Key, First: d.First, Yen: -d.Amount, Category: d.Category, Every: 1, MonthsLater: d.MonthsLater, PaymentDay: d.PaymentDay}
			if c.Kind == "card" {
				rule.Card = c.Source
			}
			rules, err := monthlyRules(rule, d.Parts)
			if err != nil {
				return ScheduleReview{}, err
			}
			for _, old := range s.Schedule.Rules {
				base, _, _ := strings.Cut(old.ID, "-part-")
				if base == rule.ID {
					return ScheduleReview{}, ErrSchedule
				}
			}
			if len(d.Parts) > 0 {
				req.origins = append(req.origins, BundleOrigin{ID: rule.ID, Name: strings.TrimSpace(d.Category), First: d.First, Amount: d.Amount, Parts: slices.Clone(d.Parts)})
				if req.bundles == nil {
					req.bundles = map[string]string{}
				}
				for _, r := range rules {
					req.bundles[r.ID] = rule.ID
				}
			}
			if c.Kind != "card" {
				source := monthlyKey(merchant{Kind: c.Kind, Source: c.Source}, 0)
				for _, r := range rules {
					req.sources[r.ID] = source
				}
			}
			req.Rules = append(req.Rules, rules...)
		default:
			return ScheduleReview{}, ErrSchedule
		}
	}
	return b.ReviewSchedule(req)
}

// 合算額は照合にだけ使い、各サービスの利用から引落を計算する。
func monthlyRules(parent Series, parts []MonthlyPart) ([]Series, error) {
	if len(parts) == 0 {
		return []Series{parent}, nil
	}
	if len(parts) < 2 || len(parts) > 20 {
		return nil, ErrSchedule
	}
	remaining := -parent.Yen
	seen := map[string]bool{}
	rules := make([]Series, 0, len(parts))
	for i, p := range parts {
		name := norm(p.Category)
		if name == "" || seen[name] || p.Amount <= 0 || p.Amount > remaining {
			return nil, ErrSchedule
		}
		remaining -= p.Amount
		seen[name] = true
		r := parent
		r.ID += "-part-" + strconv.Itoa(i+1)
		r.Category = strings.TrimSpace(p.Category)
		r.Yen = -p.Amount
		rules = append(rules, r)
	}
	if remaining != 0 {
		return nil, ErrSchedule
	}
	return rules, nil
}
