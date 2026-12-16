package consult

import (
	"time"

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

// 金額は加算分ではなく増額月の総額。カードでは利用月で判定し、引落日は別に計算する。
func (d MonthlyChoice) seasonalAmounts(c MonthlyCandidate) (map[time.Month]int64, error) {
	if d.Pattern == "semiannual" {
		if d.HighMonth < 1 || d.HighMonth > 6 || d.HighTotal <= d.Amount || d.HighTotal > 999999999 || len(d.Parts) > 0 {
			return nil, ErrSchedule
		}
		m := time.Month(d.HighMonth)
		return map[time.Month]int64{m: -d.HighTotal, m + 6: -d.HighTotal}, nil
	}
	if d.HighMonth != 0 || d.HighTotal != 0 || (d.Pattern != "fixed" && (d.Pattern != "" || c.Hint != nil)) {
		return nil, ErrSchedule
	}
	return nil, nil
}
