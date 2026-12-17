package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type PeriodBalance = domain.PeriodBalance
type PeriodAmounts = domain.PeriodAmounts
type SourceLine = domain.SourceLine
type PeriodSource = domain.PeriodSource

func (o Overview) periodLedger() domain.PeriodLedger {
	rows := make([]domain.PeriodEntry, 0, len(o.Entries))
	for _, e := range o.Entries {
		if e.Reason != "" || e.Yen == nil {
			continue
		}
		rows = append(rows, domain.PeriodEntry{Date: e.Date, Category: e.Category, Confidence: e.Confidence, Mode: e.Mode, Budget: e.Budget, Yen: *e.Yen})
	}
	return domain.PeriodLedger{Required: o.Required, Planned: o.Planned, Impact: o.Impact, Entries: rows}
}
