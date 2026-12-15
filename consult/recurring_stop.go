package consult

import (
	"fmt"
	"strings"
	"time"
)

const stopQuestion = "このサービスを今月でやめたら？"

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
	}
	return r, true, nil
}

// StopResult は会話の再照会用。個々の入出金やサービス名は含めない。
type StopResult struct {
	Cutoff, Through      string
	FirstSaving, Missing string       `json:",omitempty"`
	Before, After        *StopBalance `json:",omitempty"`
}
type StopBalance struct {
	Closing, Funding int64
	FirstGap         *Deadline `json:",omitempty"`
	DebitRisk        bool
}

func (s Snapshot) stopQuery(q Query) (Selection, error) {
	cutoff := q.Start
	if strings.TrimSpace(q.Category) == "" || cutoff < s.since() || cutoff >= s.End || q.End != s.End {
		return Selection{}, ErrCandidate
	}
	out := &StopResult{Cutoff: cutoff, Through: s.End}
	result := Selection{Version: s.Version, Start: s.since(), End: s.End, Stop: out}
	var count int
	for _, rule := range s.Schedule.Rules {
		if rule.Category == q.Category && rule.Yen < 0 {
			count++
		}
	}
	if count != 1 {
		out.Missing = "この費目では継続支出を1件に特定できません。予定の内訳を確認してください。"
		return result, nil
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
	omit := map[string]bool{}
	first := ""
	for _, l := range plan.Lines {
		if l.Category != q.Category || l.Yen >= 0 || l.Use <= cutoff || l.Payment > s.End || l.Remaining >= 0 || l.Review {
			continue
		}
		id := "series/" + l.Key
		f := facts[id]
		if f.Confidence != "estimated" || f.Date != l.Payment || f.Category != l.Category || f.Yen == nil || *f.Yen != l.Remaining || s.linked[id] != "" || s.Evidence[id].Included {
			continue
		}
		omit["fact/"+id] = true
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
	kept := events[:0]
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
	out.FirstSaving = first
	out.Before, out.After = summarize(before), summarize(after)
	return result, nil
}

func (o StopResult) Description(category string) string {
	if o.Before == nil || o.After == nil {
		return o.Missing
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
	return fmt.Sprintf("%sを%sまで利用した場合、%sの引き落としから支出が減ります。利用済みの支払いは残します。\n%sまでの見通し（補填前）\n継続　%s\n終了　%s\n登録済みの見込みを含み、未確認分と支払日未定の予算は含みません。契約や予定は変更していません。", category, o.Cutoff, o.FirstSaving, o.Through, describe(o.Before), describe(o.After))
}
