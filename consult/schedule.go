package consult

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Series の First と Last は利用日。Last は当日を含む。
// カードでは利用月から MonthsLater か月先の PaymentDay に決済する。
type Series struct {
	ID, Category, First, Last, Card string
	Every, MonthsLater, PaymentDay  int
	Yen                             int64
	ByMonth                         map[time.Month]int64
	Exceptions                      map[string]Adjustment
}

type Adjustment struct {
	Skip    bool
	Yen     *int64
	Payment string
}

type Occurrence struct {
	Key, Category, Use, Payment, Card string
	Yen                               int64
}

// Bill の Included は、利用ごとに請求総額に含まれる正の金額。
// 一部だけ含まれる場合は差額を別の支払日に計上できる。
type Bill struct {
	Card, Payment string
	Amount        int64
	Confirmed     bool
	Included      map[string]int64
}

type Allocation struct {
	Occurrence
	Covered, Remaining int64
	Review             bool
}

type Schedule struct {
	Lines []Allocation
	Rows  []Candidate
}

var ErrSchedule = errors.New("繰り返し予定または請求内訳が不正です")

func month(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func clamped(m time.Time, day int) time.Time {
	return m.AddDate(0, 0, min(day, m.AddDate(0, 1, -1).Day())-1)
}

func (rule Series) expand(from, to time.Time) ([]Occurrence, error) {
	first, err := time.Parse(time.DateOnly, rule.First)
	if err != nil || strings.TrimSpace(rule.ID) == "" || strings.TrimSpace(rule.Category) == "" || rule.Every < 1 || rule.Every > 120 || rule.MonthsLater < 0 || rule.MonthsLater > 12 {
		return nil, ErrSchedule
	}
	if rule.Card == "" && (rule.PaymentDay != 0 || rule.MonthsLater != 0) || rule.Card != "" && (rule.PaymentDay < 1 || rule.PaymentDay > 31) {
		return nil, ErrSchedule
	}
	last := to
	if rule.Last != "" {
		last, err = time.Parse(time.DateOnly, rule.Last)
		if err != nil || last.Before(first) {
			return nil, ErrSchedule
		}
	}
	for m := range rule.ByMonth {
		if m < 1 || m > 12 {
			return nil, ErrSchedule
		}
	}
	// 最初の支払いが期間に入るよう、前月以前の利用も調べる。
	begin := month(from).AddDate(0, -rule.MonthsLater, 0)
	for key, change := range rule.Exceptions {
		use, e := time.Parse("2006-01", key)
		if e != nil || (rule.Last != "" && clamped(use, first.Day()).After(last)) || use.Before(month(first)) || use.After(month(last)) || ((use.Year()-first.Year())*12+int(use.Month()-first.Month()))%rule.Every != 0 {
			return nil, ErrSchedule
		}
		if change.Skip && (change.Payment != "" || change.Yen != nil) {
			return nil, ErrSchedule
		}
		if change.Payment != "" {
			paid, e := time.Parse(time.DateOnly, change.Payment)
			if e != nil || paid.Before(clamped(use, first.Day())) {
				return nil, ErrSchedule
			}
			if !paid.Before(from) && !paid.After(to) && use.Before(begin) {
				if use.Before(month(from).AddDate(0, -120, 0)) {
					return nil, ErrSchedule
				}
				begin = use
			}
		}
	}
	if begin.Before(month(first)) {
		begin = month(first)
	}
	var result []Occurrence
	for m := begin; !m.After(to) && !m.After(last); m = m.AddDate(0, 1, 0) {
		if ((m.Year()-first.Year())*12+int(m.Month()-first.Month()))%rule.Every != 0 {
			continue
		}
		use := clamped(m, first.Day())
		if use.After(last) || use.After(to) {
			continue
		}
		key := m.Format("2006-01")
		delta := rule.Exceptions[key]
		if delta.Skip {
			continue
		}
		value := rule.Yen
		if n, ok := rule.ByMonth[m.Month()]; ok {
			value = n
		}
		if delta.Yen != nil {
			value = *delta.Yen
		}
		if value == math.MinInt64 || value == 0 || rule.Card != "" && value > 0 {
			return nil, ErrSchedule
		}
		payment := use
		if rule.Card != "" {
			payment = clamped(m.AddDate(0, rule.MonthsLater, 0), rule.PaymentDay)
		}
		if delta.Payment != "" {
			payment, _ = time.Parse(time.DateOnly, delta.Payment)
		}
		if payment.Before(use) || payment.Year() > 9999 {
			return nil, ErrSchedule
		}
		if payment.Before(from) || use.Before(from) && payment.After(to) {
			continue
		}
		result = append(result, Occurrence{rule.ID + "/" + key, rule.Category, use.Format(time.DateOnly), payment.Format(time.DateOnly), rule.Card, value})
	}
	return result, nil
}

// BuildSchedule は本人が確認する候補を生成する。請求に含まれる額が不明なら
// 同じカードの同じ支払月の行を保留し、自動で確定しない。
func BuildSchedule(start, end string, rules []Series, bills []Bill) (Schedule, error) {
	from, to, err := dates(start, end)
	if err != nil {
		return Schedule{}, err
	}
	return buildSchedule(from, to, rules, bills)
}

// 予測の上限は1年。過去の照合や利用日を含む記録は別に保持する。
func (s Snapshot) scheduleFor(data ScheduleData) (Schedule, error) {
	_, to, e := dates(s.since(), s.End)
	from, err := time.Parse(time.DateOnly, s.Start)
	if e != nil || err != nil || s.Start > s.since() || to.After(from.AddDate(10, 0, 0)) {
		return Schedule{}, ErrSchedule
	}
	return buildSchedule(from, to, data.Rules, data.Bills)
}
func buildSchedule(from, to time.Time, rules []Series, bills []Bill) (Schedule, error) {
	start := from.Format(time.DateOnly)
	out := Schedule{}
	keys := map[string]int{}
	ids := map[string]bool{}
	for _, rule := range rules {
		if ids[rule.ID] {
			return Schedule{}, ErrSchedule
		}
		ids[rule.ID] = true
		rows, err := rule.expand(from, to)
		if err != nil {
			return Schedule{}, err
		}
		for _, row := range rows {
			keys[row.Key] = len(out.Lines)
			out.Lines = append(out.Lines, Allocation{Occurrence: row, Remaining: row.Yen})
		}
	}
	byMonth := map[string]Bill{}
	for _, b := range bills {
		_, err := time.Parse(time.DateOnly, b.Payment)
		if err != nil || strings.TrimSpace(b.Card) == "" || b.Amount < 0 || b.Payment < start {
			return Schedule{}, ErrSchedule
		}
		k := b.Card + "/" + b.Payment[:7]
		if _, dup := byMonth[k]; dup {
			return Schedule{}, ErrSchedule
		}
		byMonth[k] = b
		left := b.Amount
		for id, n := range b.Included {
			i, ok := keys[id]
			if !ok || n < 0 || n > left {
				return Schedule{}, ErrSchedule
			}
			line := &out.Lines[i]
			if line.Card != b.Card || b.Payment < line.Use || n > -line.Remaining {
				return Schedule{}, ErrSchedule
			}
			line.Covered += n
			line.Remaining += n
			left -= n
		}
		value := -b.Amount
		confidence := "estimated"
		if b.Confirmed {
			confidence = "confirmed"
		}
		out.Rows = append(out.Rows, Candidate{Fact: Fact{ID: "bill/" + k, Category: b.Card + " 請求", Date: b.Payment, Yen: &value, Confidence: confidence}, Evidence: Evidence{Source: "カード別請求"}})
	}
	for i := range out.Lines {
		line := &out.Lines[i]
		if line.Remaining == 0 {
			continue
		}
		if b, exists := byMonth[line.Card+"/"+line.Payment[:7]]; exists {
			if _, ok := b.Included[line.Key]; !ok {
				line.Review = true
			}
		}
		value := line.Remaining
		confidence := "estimated"
		source := "利用日 " + line.Use
		if line.Card != "" {
			source += " ・ " + line.Card
		}
		if line.Review {
			confidence = "unknown"
			source += " ・ 請求への包含を要確認"
		}
		out.Rows = append(out.Rows, Candidate{Fact: Fact{ID: "series/" + line.Key, Category: line.Category, Date: line.Payment, Yen: &value, Confidence: confidence}, Evidence: Evidence{Source: source}})
	}
	if len(out.Rows) > 1000 || len(out.Lines) > 1000 {
		return Schedule{}, fmt.Errorf("%w（候補は1000件まで）", ErrSchedule)
	}
	return out, nil
}

// BillRevision は同じカード・引落月の直前の登録内容。残高計算には使わない。
// 履歴のない旧データと初回登録は区別する。
type BillRevision struct {
	First             bool
	Payment           string
	Amount            int64
	Confirmed         bool
	AllocationChanged bool
}

type ScheduleData struct {
	BillHistory      map[string]BillRevision `json:",omitempty"`
	PostponementFees map[string]int64        `json:",omitempty"`
	Origins          []BundleOrigin          `json:",omitempty"`
	MonthlySources   map[string]string       `json:",omitempty"`
	BundleLinks      []BundleLink            `json:",omitempty"`
	InvoiceCards     map[string]string       `json:",omitempty"`
	CardAliases      map[string]string       `json:",omitempty"`
	Monthly          map[string]string       `json:",omitempty"`
	Rules            []Series
	Bills            []Bill
}

func (v ScheduleData) clone() ScheduleData {
	v.BillHistory = maps.Clone(v.BillHistory)
	v.PostponementFees = maps.Clone(v.PostponementFees)
	v.InvoiceCards = maps.Clone(v.InvoiceCards)
	v.CardAliases = maps.Clone(v.CardAliases)
	v.Monthly = maps.Clone(v.Monthly)
	v.Origins = slices.Clone(v.Origins)
	for i := range v.Origins {
		v.Origins[i].Parts = slices.Clone(v.Origins[i].Parts)
	}
	v.MonthlySources = maps.Clone(v.MonthlySources)
	v.BundleLinks = slices.Clone(v.BundleLinks)
	v.Rules = slices.Clone(v.Rules)
	v.Bills = slices.Clone(v.Bills)
	for i, r := range v.Rules {
		v.Rules[i].ByMonth = maps.Clone(r.ByMonth)
		changes := maps.Clone(r.Exceptions)
		for key, c := range changes {
			if c.Yen != nil {
				n := *c.Yen
				c.Yen = &n
				changes[key] = c
			}
		}
		v.Rules[i].Exceptions = changes
	}
	for i, b := range v.Bills {
		v.Bills[i].Included = maps.Clone(b.Included)
	}
	return v
}

// SinglePayment は選択した回の入出金日と正の総額だけを受け取る。
type SinglePayment struct {
	Key, Payment string
	Amount       int64
}

type SingleDifference struct{ Before, After Allocation }

type ScheduleInput struct {
	Postpone      *Postpone         `json:",omitempty"`
	IncomeChoices map[string]string `json:",omitempty"`
	origins       []BundleOrigin
	sources       map[string]string
	reuse         map[string]string
	bundles       map[string]string
	overlapToken  string
	Single        *SinglePayment
	StatementKey  string
	InvoiceSource *InvoiceSource
	monthly       map[string]string
	Assignments   []Assignment
	Decisions     []Decision
	Version       string
	Rules         []Series
	Bills         []Bill
}
type ScheduleChange struct {
	ID            string
	Before, After *Fact
}
type BillDifference struct {
	ReleasedFee   int64 `json:",omitempty"`
	Card, Month   string
	Before, After *Bill
	Delta         int64
}

type ScheduleReview struct {
	InvoicePayments              map[string][]BundlePayment `json:",omitempty"`
	Postponed                    *Postponed                 `json:",omitempty"`
	IncomeOverlaps               []IncomeOverlap            `json:",omitempty"`
	Bundles                      []BundleHistory            `json:",omitempty"`
	Reused                       []BundleLink               `json:",omitempty"`
	Overlap                      *BundleOverlap             `json:",omitempty"`
	Single                       *SingleDifference          `json:",omitempty"`
	MatchedIncome, MatchedDebits []Pair                     `json:",omitempty"`
	Assigned, Unresolved         []CardPurchase
	Pairs                        []Pair
	BillDifferences              []BillDifference
	ID, Version                  string
	Schedule                     Schedule
	Changes                      []ScheduleChange
	Before, After                Scenario
}

// ReviewSchedule は対象の利用月を再展開し、請求と内訳の片側だけを反映しない。
func (b *Book) ReviewSchedule(in ScheduleInput) (ScheduleReview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := clone(b.state)
	if s.Version != in.Version {
		return ScheduleReview{}, ErrStale
	}
	var postponed *Postponed
	if q := in.Postpone; q != nil {
		if in.Single != nil || len(in.Bills)+len(in.Rules)+len(in.Assignments)+len(in.monthly)+len(in.IncomeChoices) != 0 || in.StatementKey != "" || in.InvoiceSource != nil {
			return ScheduleReview{}, ErrSchedule
		}
		var e error
		in.Bills, postponed, e = s.postpone(*q)
		if e != nil {
			return ScheduleReview{}, e
		}
		for _, d := range in.Decisions {
			if d.Scheduled != q.From && d.Scheduled != q.To {
				return ScheduleReview{}, ErrSchedule
			}
		}
	}
	var single *SingleDifference
	if q := in.Single; q != nil {
		if len(in.Rules)+len(in.Bills)+len(in.Assignments)+len(in.monthly) != 0 || in.StatementKey != "" || in.InvoiceSource != nil || q.Amount <= 0 || q.Amount > 999999999 {
			return ScheduleReview{}, ErrSchedule
		}
		for _, decision := range in.Decisions {
			if decision.Scheduled != "series/"+q.Key {
				return ScheduleReview{}, ErrSchedule
			}
		}
		date, e := time.Parse(time.DateOnly, q.Payment)
		if e != nil {
			return ScheduleReview{}, ErrSchedule
		}
		candidate, e := s.adjustOne(q.Key, date.Format("2006年1月"), date.Format("2"), q.Amount)
		if e != nil || candidate.Rule == nil {
			return ScheduleReview{}, ErrSchedule
		}
		in.Rules = []Series{*candidate.Rule}
		single = &SingleDifference{Before: *candidate.Before, After: *candidate.After}
	}
	if len(in.Rules)+len(in.Bills)+len(in.monthly) == 0 || len(in.Rules)+len(in.Bills) > 1000 {
		return ScheduleReview{}, ErrSchedule
	}
	// カードの一部の月だけ更新しても既存の請求と他のルールを保持する。
	receipt, err := b.validateStatement(in.StatementKey, in.InvoiceSource, nil)
	if err != nil {
		return ScheduleReview{}, err
	}
	merged := s.Schedule
	if in.InvoiceSource != nil {
		if err := merged.linkInvoice(in); err != nil {
			return ScheduleReview{}, err
		}
	}
	if len(in.monthly) > 0 {
		if merged.Monthly == nil {
			merged.Monthly = map[string]string{}
		}
		maps.Copy(merged.Monthly, in.monthly)
		if len(merged.Monthly) > 2000 {
			return ScheduleReview{}, ErrLimit
		}
	}
	seen := map[string]bool{}
	for _, rule := range in.Rules {
		if seen[rule.ID] {
			return ScheduleReview{}, ErrSchedule
		}
		seen[rule.ID] = true
		found := false
		for i, old := range merged.Rules {
			if old.ID == rule.ID {
				merged.Rules[i] = rule
				found = true
				break
			}
		}
		if !found {
			merged.Rules = append(merged.Rules, rule)
		}
	}
	seen = map[string]bool{}
	for _, bill := range in.Bills {
		if len(bill.Payment) != 10 {
			return ScheduleReview{}, ErrSchedule
		}
		key := bill.Card + "/" + bill.Payment[:7]
		if seen[key] {
			return ScheduleReview{}, ErrSchedule
		}
		seen[key] = true
		found := false
		for i, old := range merged.Bills {
			if old.Card == bill.Card && old.Payment[:7] == bill.Payment[:7] {
				// 内訳なしと空の内訳を往復しただけでは履歴を進めない。
				if maps.Equal(old.Included, bill.Included) {
					bill.Included = old.Included
				}
				merged.Bills[i] = bill
				found = true
				break
			}
		}
		if !found {
			merged.Bills = append(merged.Bills, bill)
		}
	}
	if len(merged.Rules)+len(merged.Bills) > 1000 {
		return ScheduleReview{}, ErrSchedule
	}
	old, err := s.scheduleFor(b.state.Schedule)
	if err != nil {
		return ScheduleReview{}, err
	}
	plan, err := s.scheduleFor(merged)
	if err != nil {
		return ScheduleReview{}, err
	}
	before, err := b.state.Compare(nil)
	if err != nil {
		return ScheduleReview{}, err
	}
	review := ScheduleReview{Version: s.Version, Schedule: plan, Before: before.Current}
	pending, err := b.state.checkIncome(in, &merged, old, &review)
	if err != nil {
		return ScheduleReview{}, err
	}
	if pending {
		return review, nil
	}
	plan = review.Schedule
	if len(in.bundles) > 0 || len(in.reuse) > 0 {
		overlap, err := s.bundleOverlap(in, plan.Lines)
		if err != nil {
			return ScheduleReview{}, err
		}
		if overlap != nil && overlap.Token != in.overlapToken {
			review.Overlap = overlap
			review.After = review.Before
			return review, nil
		}
		if len(in.reuse) > 0 {
			review.Reused, err = merged.reuseParts(in.reuse, overlap)
			if err != nil {
				return ScheduleReview{}, err
			}
			plan, err = s.scheduleFor(merged)
			if err != nil {
				return ScheduleReview{}, err
			}
			review.Schedule = plan
		}
	}
	for _, rule := range in.Rules {
		if rule.Card != "" {
			delete(merged.MonthlySources, rule.ID)
		}
		if source := in.sources[rule.ID]; source != "" && in.reuse[rule.ID] == "" {
			if merged.MonthlySources == nil {
				merged.MonthlySources = map[string]string{}
			}
			merged.MonthlySources[rule.ID] = source
		}
	}
	merged.Origins = append(merged.Origins, in.origins...)
	if len(in.Rules) > 0 {
		review.Bundles, err = s.bundleHistory(merged, plan.Lines, in.Rules)
		if err != nil {
			return ScheduleReview{}, err
		}
	}
	priorBills := map[string]Bill{}
	for _, v := range b.state.Schedule.clone().Bills {
		priorBills[v.Card+"/"+v.Payment[:7]] = v
	}
	for _, bill := range merged.Bills {
		delta := BillDifference{Card: bill.Card, Month: bill.Payment[:7], After: &bill, Delta: bill.Amount}
		if prior, ok := priorBills[bill.Card+"/"+delta.Month]; ok {
			if reflect.DeepEqual(prior, bill) {
				continue
			}
			if postponed == nil && (prior.Amount != bill.Amount || prior.Confirmed != bill.Confirmed || !maps.Equal(prior.Included, bill.Included)) {
				// 総額や内訳を訂正したときは試算時の手数料を新しい請求の根拠にしない。
				k := billKey(bill)
				delta.ReleasedFee = merged.PostponementFees[k]
				delete(merged.PostponementFees, k)
				if len(merged.PostponementFees) == 0 {
					merged.PostponementFees = nil
				}
			}
			delta.Before = &prior
			delta.Delta -= prior.Amount
		}
		if merged.BillHistory == nil {
			merged.BillHistory = map[string]BillRevision{}
		}
		revision := BillRevision{First: true}
		if prior := delta.Before; prior != nil {
			revision = BillRevision{Payment: prior.Payment, Amount: prior.Amount, Confirmed: prior.Confirmed, AllocationChanged: !maps.Equal(prior.Included, bill.Included)}
		}
		merged.BillHistory[billKey(bill)] = revision
		review.BillDifferences = append(review.BillDifferences, delta)
	}
	previous := map[string]Candidate{}
	for _, row := range old.Rows {
		previous[row.Fact.ID] = row
	}
	unchanged := make([]Fact, 0, len(s.Facts))
	prior := map[string]Fact{}
	for _, f := range s.Facts {
		oldRow, managed := previous[f.ID]
		if !managed {
			unchanged = append(unchanged, f)
			continue
		}
		oldRow.Evidence.Included = s.Evidence[f.ID].Included
		if !reflect.DeepEqual(f, oldRow.Fact) || s.Evidence[f.ID] != oldRow.Evidence {
			return ScheduleReview{}, ErrConflict
		}
		prior[f.ID] = f
		delete(s.Evidence, f.ID)
	}
	s.Facts = unchanged
	if s.Evidence == nil {
		s.Evidence = map[string]Evidence{}
	}
	for _, row := range plan.Rows {
		f := row.Fact
		change := ScheduleChange{ID: f.ID, After: &f}
		if old, ok := prior[f.ID]; ok {
			change.Before = &old
			delete(prior, f.ID)
		}
		if !reflect.DeepEqual(change.Before, change.After) {
			review.Changes = append(review.Changes, change)
		}
		s.Facts = append(s.Facts, f)
		if b.state.Evidence[f.ID].Included {
			if !reflect.DeepEqual(change.Before, change.After) {
				return ScheduleReview{}, ErrConflict
			}
			row.Evidence.Included = true
		}
		s.Evidence[f.ID] = row.Evidence
	}
	for _, row := range old.Rows {
		if f, ok := prior[row.Fact.ID]; ok {
			review.Changes = append(review.Changes, ScheduleChange{ID: f.ID, Before: &f})
		}
	}
	if single != nil {
		if len(review.Changes) != 1 || review.Changes[0].ID != "series/"+single.Before.Key || review.Changes[0].Before == nil || review.Changes[0].After == nil {
			return ScheduleReview{}, ErrSchedule
		}
		review.Single = single
	}
	s.Schedule = merged
	if postponed != nil {
		review.Postponed = postponed
	} else if err := s.assign(in, &review); err != nil {
		return ScheduleReview{}, err
	}
	if len(review.Unresolved) > 0 {
		return review, nil
	}
	var e error
	touched := map[string]bool{}
	for _, change := range review.Changes {
		touched[change.ID] = true
	}
	review.Pairs, e = s.reconcileRows(in.Decisions, touched)
	if e != nil {
		return ScheduleReview{}, e
	}
	if len(review.Pairs) > 0 {
		return review, nil
	}
	review.MatchedIncome, review.MatchedDebits = s.matchedPayments(touched)
	after, err := s.Compare(nil)
	if err != nil {
		return ScheduleReview{}, err
	}
	review.After = after.Current
	review.InvoicePayments = invoicePayments(merged.Bills)
	if postponed != nil {
		matched := s.linked[in.Postpone.From] != "" || s.linked[in.Postpone.To] != ""
		postponed.Impact = &PostponeImpact{Through: s.End, Matched: matched,
			Planned:  postponed.compare(before.Current.Forecast, after.Current.Forecast, matched),
			Required: postponed.compare(before.Required, after.Required, matched)}
	}
	if len(review.Assigned) == 0 && reflect.DeepEqual(merged, b.state.Schedule) && maps.Equal(s.linked, b.state.linked) {
		return review, nil
	}
	review.ID, err = b.stageStatement(s, len(review.Changes), receipt)
	return review, err
}

func managedID(id string) bool {
	return strings.HasPrefix(id, "purchase/") || strings.HasPrefix(id, "series/") || strings.HasPrefix(id, "bill/")
}
