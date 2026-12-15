package consult

import (
	"fmt"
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
	var count int
	for _, rule := range s.Schedule.Rules {
		if rule.Category == q.Category && rule.Yen < 0 {
			count++
		}
	}
	if count != 1 {
		r.Text = "この費目では継続支出を1件に特定できません。予定の内訳を確認してください。"
		return r, true, nil
	}
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return Reply{}, true, err
	}
	events, err := s.base()
	if err != nil {
		return Reply{}, true, err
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
	r.Sources = []Source{source("継続支出の終了試算", q.Category+" ・ "+sourcePeriod(s.since(), s.End), "利用日が"+cutoff+"より後の支払見込みだけを除外。請求に含まれる分、照合済みの明細、確定分は残します。")}
	if first == "" {
		r.Text = fmt.Sprintf("%sを%sまで利用すると、%sまでに減らせる支払見込みは見つかりません。未確認分と期間外の決済は試算対象外です。", q.Category, cutoff, s.End)
		return r, true, nil
	}
	before, err := s.scenario(events, nil, nil)
	if err != nil {
		return Reply{}, true, err
	}
	kept := events[:0]
	for _, e := range events {
		if !omit[e.ID] {
			kept = append(kept, e)
		}
	}
	after, err := s.scenario(kept, nil, nil)
	if err != nil {
		return Reply{}, true, err
	}
	describe := func(sc Scenario) string {
		p := summarizeFunding(sc.Forecast, "")
		msg := fmt.Sprintf("期末残高%d円、必要な補填額%d円", sc.Forecast.Days[len(sc.Forecast.Days)-1].Closing, p.Total)
		if len(p.Deadlines) > 0 {
			msg += fmt.Sprintf("（初回は%sまでに%d円）", p.Deadlines[0].Date, p.Deadlines[0].Additional)
		}
		if len(p.DebitRisks) > 0 {
			msg += "。同日の引落順にも注意してください"
		}
		return msg
	}
	r.Text = fmt.Sprintf("%sを%sまで利用した場合、%sの引き落としから支出が減ります。利用済みの支払いは残します。\n%sまでの見通し（補填前）\n継続　%s\n終了　%s\n登録済みの見込みを含み、未確認分と支払日未定の予算は含みません。契約や予定は変更していません。", q.Category, cutoff, first, s.End, describe(before), describe(after))
	if gaps := s.budgetGaps(); len(gaps) > 0 {
		r.BudgetChecks = []BudgetCheck{{"現在の予算", gaps}}
	}
	return r, true, nil
}
