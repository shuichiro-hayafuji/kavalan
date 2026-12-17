package consult

import "strings"

// 方針の本文は照会履歴に複製しない。対象日の記録から適用状態を判断する。
type policyEvidence struct {
	checked, paused bool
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

func (p *policyEvidence) selection(s Snapshot, q Query, r Selection, src *Source) {
	switch q.Kind {
	case "policies":
		var spans []PolicySpan
		for _, b := range r.Budgets {
			spans = append(spans, s.policySpan(b, q.Start))
		}
		p.describe(src, spans)
	case "policy_period":
		p.describe(src, r.PolicySpans)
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
		return "照会した期間に方針の休止日があるため、方針に基づく提案は控えました。対象日は「照会と試算」で確認できます。"
	}
	if p.checked {
		return "AIの解釈（今回の質問と照会結果に基づきます）\n本人の方針としては保存しません。\n" + raw
	}
	return raw
}
