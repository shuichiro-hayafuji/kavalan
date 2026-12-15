package consult

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

const stopQuestion = "このサービスを今月でやめたら？"

var namedStopQuestion = regexp.MustCompile(`^(.+?)を[ 　]*今月末?で(?:まとめて|一緒に)?(?:解約したら|やめたら|辞めたら|止めたら)(?:どうなる|どうなりますか|いくら浮く|いくら減る)?$`)

// 名指しの試算は会話の最初から使える。直前の照会に対する「このサービス」は既存の文脈で扱う。
func (s Snapshot) namedStop(question string) (Reply, bool, error) {
	if len(question) > 512 {
		return Reply{}, false, nil
	}
	raw := strings.TrimRight(strings.TrimSpace(question), "？?。")
	m := namedStopQuestion.FindStringSubmatch(raw)
	if m == nil {
		return Reply{}, false, nil
	}
	name := strings.TrimSpace(m[1])
	if name == "" || name == "このサービス" || name == "それ" || name == "これ" {
		return Reply{}, false, nil
	}
	names, ambiguous := s.stopNames(name)
	if ambiguous {
		return Reply{Version: s.Version, LocalPreview: true, groupStop: true, Text: "サービス名の区切りを特定できません。登録名を「、」で区切ってください。"}, true, nil
	}
	if len(names) > 1 {
		day, err := time.Parse(time.DateOnly, s.since())
		if err != nil {
			return Reply{}, true, err
		}
		req := StopTogether{Categories: names, Start: month(day).AddDate(0, 1, -1).Format(time.DateOnly), End: s.End}
		return s.groupStopReply(req)
	}
	q := Query{Kind: "recurring_period", Start: s.since(), End: s.since(), Category: name}
	selected, err := s.Select(q)
	if err != nil {
		return Reply{}, true, err
	}
	var c recurringContext
	c.record(q, selected.Recurring)
	return c.stop(s, Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}, false)
}

// 今月は残高基準日の暦月。照会中の家計期間を使う場合は別の操作にする。
func (c recurringContext) stop(s Snapshot, r Reply, period bool) (Reply, bool, error) {
	r.recurring = c
	if len(c.spans) != 1 {
		return c.choose(r), true, nil
	}
	q := c.spans[0]
	day, err := time.Parse(time.DateOnly, s.since())
	if err != nil {
		return Reply{}, true, err
	}
	cutoff := month(day).AddDate(0, 1, -1).Format(time.DateOnly)
	if period {
		cutoff = q.End
	}
	if cutoff < s.since() || cutoff >= s.End {
		r.Text = "終了日の翌日以降を試算できません。見通しの期間内で終了日を選んでください。"
		return r, true, nil
	}
	if q.Category == "" {
		r.Text = "どのサービスをやめる想定ですか？　費目を選んでから、もう一度試算してください。"
		return r, true, nil
	}
	request := Query{Kind: "recurring_stop", Start: cutoff, End: s.End, Category: q.Category}
	result, err := s.Select(request)
	if err != nil {
		return Reply{}, true, err
	}
	r.Sources = []Source{selectionSource(request, result)}
	r.Text = result.Stop.Description(q.Category)
	if result.Stop.Before != nil {
		r.stopCompared = true
		r.stopView = &stopView{names: []string{q.Category}, result: result.Stop}
	}
	return r, true, nil
}

// StopResult は会話の再照会用。個々の入出金やサービス名は含めない。
type StopResult struct {
	omit                 map[string]bool
	WithoutIncome        *StopIncome `json:",omitempty"`
	Cutoff, Through      string
	FirstByCategory      []string     `json:",omitempty"`
	FirstRetained        string       `json:",omitempty"`
	RetainedYen          int64        `json:",omitempty"`
	FirstSaving, Missing string       `json:",omitempty"`
	Before, After        *StopBalance `json:",omitempty"`
}
type StopBalance struct {
	Closing, Funding int64
	FirstGap         *Deadline `json:",omitempty"`
	DebitRisk        bool
}

func (s Snapshot) stopQuery(q Query) (Selection, error) {
	return s.stopCategories([]string{q.Category}, q.Start, q.End)
}

func (s Snapshot) stopCategories(names []string, cutoff, end string) (Selection, error) {
	if _, err := time.Parse(time.DateOnly, cutoff); err != nil || cutoff < s.since() || cutoff >= s.End || end != s.End || len(names) == 0 || len(names) > maxStopNames {
		return Selection{}, ErrCandidate
	}
	out := &StopResult{Cutoff: cutoff, Through: s.End}
	result := Selection{Version: s.Version, Start: s.since(), End: s.End, Stop: out}
	counts := map[string]int{}
	for _, rule := range s.Schedule.Rules {
		if rule.Yen < 0 {
			counts[rule.Category]++
		}
	}
	targets := map[string]int{}
	for i, name := range names {
		if strings.TrimSpace(name) == "" {
			return Selection{}, ErrCandidate
		}
		if _, dup := targets[name]; dup || counts[name] != 1 {
			out.Missing = "この費目では継続支出を1件に特定できません。予定の内訳を確認してください。"
			if len(names) > 1 {
				out.Missing = fmt.Sprintf("%d番目の継続支出を1件に特定できません。登録名と重複を確認してください。全体の試算は保留しました。", i+1)
			}
			return result, nil
		}
		targets[name] = i
	}
	if len(names) > 1 {
		out.FirstByCategory = make([]string, len(names))
	}
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return Selection{}, err
	}
	events, err := s.base()
	if err != nil {
		return Selection{}, err
	}
	facts := map[string]Fact{}
	for _, f := range s.Facts {
		facts[f.ID] = f
	}
	// 終了日までの利用分で、終了後の残高に反映する支払いだけを拾う。
	used := map[string]bool{}
	retain := func(id string, amount int64) error {
		f := facts[id]
		if amount <= 0 || f.Date <= cutoff || f.Date > s.End || f.Confidence == "unknown" || f.Yen == nil || *f.Yen > -amount || s.linked[id] != "" || s.Evidence[id].Included {
			return nil
		}
		if out.FirstRetained == "" || f.Date < out.FirstRetained {
			out.FirstRetained = f.Date
			out.RetainedYen = 0
		}
		if f.Date == out.FirstRetained {
			if out.RetainedYen > math.MaxInt64-amount {
				return ErrCandidate
			}
			out.RetainedYen += amount
		}
		return nil
	}
	for _, l := range plan.Lines {
		if _, ok := targets[l.Category]; !ok || l.Yen >= 0 || l.Use > cutoff {
			continue
		}
		used[l.Key] = true
		if !l.Review && l.Remaining < 0 {
			if err := retain("series/"+l.Key, -l.Remaining); err != nil {
				return Selection{}, err
			}
		}
	}
	for _, bill := range s.Schedule.Bills {
		for key, n := range bill.Included {
			if used[key] {
				if err := retain("bill/"+bill.Card+"/"+bill.Payment[:7], n); err != nil {
					return Selection{}, err
				}
			}
		}
	}
	omit := map[string]bool{}
	first := ""
	for _, l := range plan.Lines {
		if _, ok := targets[l.Category]; !ok || l.Yen >= 0 || l.Use <= cutoff || l.Payment > s.End || l.Remaining >= 0 || l.Review {
			continue
		}
		id := "series/" + l.Key
		f := facts[id]
		if f.Confidence != "estimated" || f.Date != l.Payment || f.Category != l.Category || f.Yen == nil || *f.Yen != l.Remaining || s.linked[id] != "" || s.Evidence[id].Included {
			continue
		}
		omit["fact/"+id] = true
		if len(names) > 1 {
			i := targets[l.Category]
			if out.FirstByCategory[i] == "" || l.Payment < out.FirstByCategory[i] {
				out.FirstByCategory[i] = l.Payment
			}
		}
		if first == "" || l.Payment < first {
			first = l.Payment
		}
	}
	if first == "" {
		out.Missing = fmt.Sprintf("%sまで利用すると、%sまでに減らせる支払見込みは見つかりません。未確認分と期間外の決済は試算対象外です。", cutoff, s.End)
		return result, nil
	}
	before, err := s.scenario(events, nil, nil)
	if err != nil {
		return Selection{}, err
	}
	kept := make([]forecast.Event, 0, len(events)-len(omit))
	for _, e := range events {
		if !omit[e.ID] {
			kept = append(kept, e)
		}
	}
	after, err := s.scenario(kept, nil, nil)
	if err != nil {
		return Selection{}, err
	}
	summarize := func(sc Scenario) *StopBalance {
		p := summarizeFunding(sc.Forecast, "")
		b := &StopBalance{Closing: sc.Forecast.Days[len(sc.Forecast.Days)-1].Closing, Funding: p.Total, DebitRisk: len(p.DebitRisks) > 0}
		if len(p.Deadlines) > 0 {
			b.FirstGap = &p.Deadlines[0]
		}
		return b
	}
	out.omit = omit
	out.FirstSaving = first
	out.Before, out.After = summarize(before), summarize(after)
	estimates := s.estimatedIncome(s.since(), s.End, "")
	if count := omitEstimatedIncome(events, estimates); count > 0 {
		omitEstimatedIncome(kept, estimates)
		noIncome, err := s.scenario(events, nil, nil)
		if err != nil {
			return Selection{}, err
		}
		stopped, err := s.scenario(kept, nil, nil)
		if err != nil {
			return Selection{}, err
		}
		out.WithoutIncome = &StopIncome{Count: count, Before: summarize(noIncome), After: summarize(stopped), FirstIncrease: firstFundingIncrease(summarizeFunding(after.Forecast, ""), summarizeFunding(stopped.Forecast, ""))}
	}
	return result, nil
}

func (o StopResult) Description(category string) string { return o.describe(category, false) }

func (o StopResult) describe(category string, exclude bool) string {
	scope := "登録済みの見込みを含み、未確認分と支払日未定の予算は含みません。"
	if alt := o.WithoutIncome; exclude && alt != nil {
		o.Before, o.After = alt.Before, alt.After
		scope = fmt.Sprintf("見込み入金%d件を除外。確定入金と見込みの支出は残し、未確認分と支払日未定の予算は含みません。", alt.Count)
	}
	retained := ""
	if o.FirstRetained != "" {
		retained = fmt.Sprintf("\n終了日までの利用分で、最初に残る引き落としは%sの%d円です（内訳を確認できる分、見込みを含む）。", o.FirstRetained, o.RetainedYen)
	}
	if o.Before == nil || o.After == nil {
		return o.Missing + retained
	}
	describe := func(b *StopBalance) string {
		msg := fmt.Sprintf("期末残高%d円、必要な補填額%d円", b.Closing, b.Funding)
		if d := b.FirstGap; d != nil {
			msg += fmt.Sprintf("（初回は%sまでに%d円）", d.Date, d.Additional)
		}
		if b.DebitRisk {
			msg += "。同日の引落順にも注意してください"
		}
		return msg
	}
	// 補填前の残高は負から正に変わる場合がある。差は非負で、符号付き整数の上限を超え得る。
	delta := uint64(o.After.Closing) - uint64(o.Before.Closing)
	contrast := fmt.Sprintf("期末残高は%d円増えます。必要な補填額は変わりません。", delta)
	if saved := o.Before.Funding - o.After.Funding; saved > 0 {
		contrast = fmt.Sprintf("期末残高は%d円増え、必要な補填額は%d円減ります。", delta, saved)
	}
	return fmt.Sprintf("%sを%sまで利用した場合、%sの引き落としから支出が減ります。利用済みの支払いは残します。%s\n%s\n%sまでの見通し（補填前）\n継続　%s\n終了　%s\n%s契約や予定は変更していません。", category, o.Cutoff, o.FirstSaving, retained, contrast, o.Through, describe(o.Before), describe(o.After), scope)
}
