package consult

import "time"

// SemiannualHint は連続した履歴に矛盾しない増額月の候補。1回の増額では周期は分からない。
type SemiannualHint struct {
	Month, Count   int
	Regular, Total int64
}

func semiannualHint(history []Observation) *SemiannualHint {
	if len(history) < 3 {
		return nil
	}
	low, high := history[0].Amount, history[0].Amount
	var highMonth int
	for _, o := range history {
		low = min(low, o.Amount)
		if highMonth == 0 || o.Amount > high {
			high = o.Amount
			date, _ := time.Parse(time.DateOnly, o.Date)
			highMonth = (int(date.Month())-1)%6 + 1
		}
	}
	if high == low {
		return nil
	}
	hint := &SemiannualHint{Month: highMonth, Regular: low, Total: high}
	for _, o := range history {
		date, _ := time.Parse(time.DateOnly, o.Date)
		if (int(date.Month())-1)%6+1 == highMonth {
			if o.Amount != high {
				return nil
			}
			hint.Count++
		} else if o.Amount != low {
			return nil
		}
	}
	return hint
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
