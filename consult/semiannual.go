package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type SemiannualHint = domain.SemiannualHint

func charges(history []Observation) []domain.Charge {
	rows := make([]domain.Charge, len(history))
	for i, o := range history {
		rows[i] = domain.Charge{Date: o.Date, Amount: o.Amount}
	}
	return rows
}

func semiannualHint(history []Observation) *SemiannualHint {
	return domain.DetectSemiannual(charges(history))
}
