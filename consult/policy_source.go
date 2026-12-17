package consult

import (
	"fmt"
	"strings"
	"time"
)

// 方針の本文は照会履歴に複製しない。対象日の記録から適用状態を判断する。
type policyEvidence struct {
	checked, paused bool
	records         []string
}

func (p *policyEvidence) describe(src *Source, spans []PolicySpan) {
	p.checked = true
	if len(spans) == 0 {
		src.Detail += " 対象の予算に該当する方針はありません。"
		return
	}
	var lines []string
	for _, v := range spans {
		status := "本人の方針は未設定"
		if v.Pause {
			status = "方針を休止中"
			p.paused = true
		} else if v.Text != "" {
			status = "本人が設定した方針を参照"
		}
		lines = append(lines, sourcePeriod(v.Start, v.End)+"　"+status)
	}
	src.Detail += "\n" + strings.Join(lines, "\n")
}

// 休止日を含む場合にも、本人が登録した有効な区間は確認できるようにする。
func (p *policyEvidence) record(s Snapshot, q Query, r Selection, spans []PolicySpan) {
	if len(r.Budgets) != 1 {
		return
	}
	b := r.Budgets[0]
	label := "対象日"
	if q.Kind == "policy_period" {
		label = "対象期間"
		if b.Start <= s.since() && s.since() <= b.End {
			label = "今月"
		} else {
			for _, current := range s.Budgets {
				if current.Category != b.Category || current.Start > s.since() || current.End < s.since() {
					continue
				}
				if end, e := time.Parse(time.DateOnly, current.End); e == nil && end.AddDate(0, 0, 1).Format(time.DateOnly) == b.Start {
					label = "翌月"
				}
			}
		}
	}
	p.records = append(p.records, fmt.Sprintf("%sの予算残は%d円です。", q.Category, r.Remaining[b.ID]))
	for _, v := range spans {
		value := "は未設定"
		switch {
		case v.Pause:
			value = "は休止"
		case v.Text != "":
			value = "「" + v.Text + "」"
		}
		p.records = append(p.records, label+"の方針"+value+"（"+sourcePeriod(v.Start, v.End)+"）")
	}
}

func (p *policyEvidence) selection(s Snapshot, q Query, r Selection, src *Source) {
	switch q.Kind {
	case "policies":
		var spans []PolicySpan
		for _, b := range r.Budgets {
			spans = append(spans, s.policySpan(b, q.Start))
		}
		p.describe(src, spans)
		p.record(s, q, r, spans)
	case "policy_period":
		p.describe(src, r.PolicySpans)
		p.record(s, q, r, r.PolicySpans)
	case "budget_pair":
		var spans []PolicySpan
		for _, b := range []*PeriodBudget{r.BudgetPair.Current, r.BudgetPair.Next} {
			if b != nil {
				spans = append(spans, b.Policies...)
			}
		}
		p.describe(src, spans)
	}
}

func (p *policyEvidence) shopping(s Snapshot, q Shopping, a Advice, src *Source) {
	var spans []PolicySpan
	for _, b := range s.Budgets {
		if b.Category != a.Category {
			continue
		}
		if b.ID == q.BudgetID && b.Start <= a.Use && a.Use <= b.End {
			spans = append(spans, s.policySpan(b, a.Use))
		}
		if a.Later != nil && b.Start <= a.Later.Date && a.Later.Date <= b.End {
			spans = append(spans, s.policySpan(b, a.Later.Date))
		}
	}
	p.describe(src, spans)
}

func (p policyEvidence) answer(raw string) string {
	if p.paused {
		if len(p.records) > 0 {
			return "本人が登録した予算と方針（休止日の提案は控えました）\n" + strings.Join(p.records, "\n")
		}
		return "照会した期間に方針の休止日があるため、方針に基づく提案は控えました。対象日は「照会と試算」で確認できます。"
	}
	if p.checked {
		return "AIの解釈（今回の質問と照会結果に基づきます）\n本人の方針としては保存しません。\n" + raw
	}
	return raw
}
