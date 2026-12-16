package consult

import (
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// CashRisk は補填前の不足と、過去に必要とした補填を除く追加手取りを区別する。
type CashRisk struct {
	Closing, DebitFirst *GapRange `json:",omitempty"`
	Prior, Additional   int64     `json:",omitempty"`
	FirstAdditional     string    `json:",omitempty"`
}

type GapRange struct {
	FirstDate, WorstDate string
	First, Maximum       int64
	Days                 int
}

func recordGap(g **GapRange, date string, amount int64) {
	if amount <= 0 {
		return
	}
	if *g == nil {
		*g = &GapRange{FirstDate: date, First: amount}
	}
	r := *g
	r.Days++
	if amount > r.Maximum {
		r.Maximum = amount
		r.WorstDate = date
	}
}

func periodRisk(days []forecast.Day) CashRisk {
	var risk CashRisk
	if len(days) > 0 {
		risk.Prior = days[0].Cumulative - days[0].Additional
	}
	for _, d := range days {
		recordGap(&risk.Closing, d.Date, -d.Closing)
		recordGap(&risk.DebitFirst, d.Date, d.DebitFirstGap)
		if d.Additional > 0 {
			if risk.FirstAdditional == "" {
				risk.FirstAdditional = d.Date
			}
			risk.Additional += d.Additional
		}
	}
	return risk
}

func (g GapRange) text() string {
	first := fmt.Sprintf("%sに%d円", g.FirstDate, g.First)
	if g.Days == 1 {
		return first
	}
	return fmt.Sprintf("計%d日。初回は%s、最大は%sに%d円", g.Days, first, g.WorstDate, g.Maximum)
}

func (r CashRisk) description() string {
	var parts []string
	if r.Closing != nil {
		parts = append(parts, "日末の不足は"+r.Closing.text())
		if r.Prior > 0 {
			if r.Additional == 0 {
				parts = append(parts, fmt.Sprintf("この期間より前に必要な%d円を補えば、日末の追加補填は不要", r.Prior))
			} else {
				parts = append(parts, fmt.Sprintf("この期間より前に必要な%d円を補っても、%sから日末の不足を補う手取りが追加で計%d円必要", r.Prior, r.FirstAdditional, r.Additional))
			}
		}
	}
	if r.DebitFirst != nil {
		parts = append(parts, "出金が先なら不足は"+r.DebitFirst.text())
	}
	if len(parts) == 0 {
		return "不足なし"
	}
	return strings.Join(parts, "。")
}

func (p CashPeriod) riskDescription() string {
	a, b := p.RequiredRisk.description(), p.PlannedRisk.description()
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
