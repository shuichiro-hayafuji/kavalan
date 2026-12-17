package consult

import (
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type CashRisk = domain.CashRisk
type GapRange = domain.GapRange

func gapText(g *GapRange) string {
	first := fmt.Sprintf("%sに%d円", g.FirstDate, g.First)
	if g.Days == 1 {
		return first
	}
	return fmt.Sprintf("計%d日。初回は%s、最大は%sに%d円", g.Days, first, g.WorstDate, g.Maximum)
}

func riskText(r CashRisk) string {
	var parts []string
	if r.Closing != nil {
		parts = append(parts, "日末の不足は"+gapText(r.Closing))
		if r.Prior > 0 {
			if r.Additional == 0 {
				parts = append(parts, fmt.Sprintf("この期間より前に必要な%d円を補えば、日末の追加補填は不要", r.Prior))
			} else {
				parts = append(parts, fmt.Sprintf("この期間より前に必要な%d円を補っても、%sから日末の不足を補う手取りが追加で計%d円必要", r.Prior, r.FirstAdditional, r.Additional))
			}
		}
	}
	if r.DebitFirst != nil {
		parts = append(parts, "出金が先なら不足は"+gapText(r.DebitFirst))
	}
	if len(parts) == 0 {
		return "不足なし"
	}
	return strings.Join(parts, "。")
}

func (p CashPeriod) riskDescription() string {
	a, b := riskText(p.RequiredRisk), riskText(p.PlannedRisk)
	if a == b {
		return "両条件とも　" + a + "。"
	}
	return "必須支出のみ　" + a + "。\n予算込み　" + b + "。"
}

// RiskSummary は不足日を聞かれたときの要約。照会履歴には収支も残す。
func (v BalanceDates) RiskSummary() string {
	var b strings.Builder
	b.WriteString("期間別の不足見込み（補填前）")
	for _, p := range v.Cash {
		fmt.Fprintf(&b, "\n\n%s\n%s", sourcePeriod(p.Start, p.End), p.riskDescription())
	}
	b.WriteString("\n\n日末の不足と出金順による不足は合算しません。収支の内訳は「照会と試算」で確認できます。")
	v.writeWarnings(&b)
	return b.String()
}
