package domain

import "time"

// DailyRate は同じ日額が続く区間。Start と End は両方を含む。
type DailyRate struct {
	Start, End string
	Days       int
	Yen        int64
}

func DailyRates(from, to time.Time, total int64) []DailyRate {
	var rates []DailyRate
	DistributeDaily(from, to, total, func(date string, amount int64) {
		if len(rates) == 0 || rates[len(rates)-1].Yen != amount {
			rates = append(rates, DailyRate{Start: date, Yen: amount})
		}
		last := &rates[len(rates)-1]
		last.Days++
		last.End = date
	})
	return rates
}
