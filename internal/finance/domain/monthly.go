package domain

import (
	"slices"
	"strings"
	"time"
)

type Charge struct {
	Date   string
	Amount int64
}
type chargeRow struct {
	Charge
	index int
}

type MonthlyPattern struct {
	Amount int64  // 1か月に1件だけの場合は金額が変わっても同じ系列とし、0を返す。
	First  string // 同額の複数契約を区別できない場合は空欄。
	Rows   []int
}

// MonthlyPatterns は同じ支払元・請求名の履歴を調べ、元の明細の位置を日付順に返す。
func MonthlyPatterns(input []Charge, since string) ([]MonthlyPattern, error) {
	if _, err := time.Parse(time.DateOnly, since); err != nil {
		return nil, ErrSchedule
	}
	list := make([]chargeRow, 0, len(input))
	for i, v := range input {
		if _, err := time.Parse(time.DateOnly, v.Date); err != nil || v.Amount <= 0 {
			return nil, ErrSchedule
		}
		if v.Date < since {
			list = append(list, chargeRow{v, i})
		}
	}
	slices.SortStableFunc(list, func(a, b chargeRow) int { return strings.Compare(a.Date, b.Date) })
	groups := map[int64][]chargeRow{}
	var keys []int64
	unique := true
	for i, o := range list {
		if i > 0 && o.Date[:7] == list[i-1].Date[:7] {
			unique = false
		}
		if len(groups[o.Amount]) == 0 {
			keys = append(keys, o.Amount)
		}
		groups[o.Amount] = append(groups[o.Amount], o)
	}
	if unique {
		keys = []int64{0}
		groups[0] = list
	}
	var patterns []MonthlyPattern
	for _, amount := range keys {
		rows := groups[amount]
		first := ""
		if amount == 0 || !ambiguousMonthly(rows, since) {
			rows, first = monthlyRun(rows, since)
			if len(rows) == 0 {
				continue
			}
		}
		p := MonthlyPattern{Amount: amount, First: first}
		for _, row := range rows {
			p.Rows = append(p.Rows, row.index)
		}
		patterns = append(patterns, p)
	}
	return patterns, nil
}

// 同額の利用が重なる月があり、直近の月とその前月に月額らしい間隔があれば本人の確認用に残す。
func ambiguousMonthly(events []chargeRow, since string) bool {
	if len(events) < 3 {
		return false
	}
	last, _ := time.Parse(time.DateOnly, events[len(events)-1].Date)
	start, _ := time.Parse(time.DateOnly, since)
	if last.Before(Month(start).AddDate(0, -3, 0)) {
		return false
	}
	recent := last.Format("2006-01")
	previous := Month(last).AddDate(0, -1, 0).Format("2006-01")
	duplicate, possible := false, false
	var prior []time.Time
	i := 0
	for j, o := range events {
		key := o.Date[:7]
		if j > 0 && key == events[j-1].Date[:7] {
			duplicate = true
		}
		if key != previous && key != recent {
			continue
		}
		date, _ := time.Parse(time.DateOnly, o.Date)
		if key == previous {
			prior = append(prior, date)
			continue
		}
		for i < len(prior) && date.Sub(prior[i]) > 38*24*time.Hour {
			i++
		}
		if i < len(prior) && date.Sub(prior[i]) >= 24*24*time.Hour {
			possible = true
		}
	}
	return duplicate && possible
}

func monthlyRun(events []chargeRow, since string) ([]chargeRow, string) {
	if len(events) < 2 {
		return nil, ""
	}
	last, _ := time.Parse(time.DateOnly, events[len(events)-1].Date)
	start, _ := time.Parse(time.DateOnly, since)
	if last.Before(Month(start).AddDate(0, -3, 0)) {
		return nil, ""
	}
	// 同じ月に同額が複数あれば、どの利用が続いているか判定できない。
	for j := 1; j < len(events); j++ {
		if events[j].Date[:7] == events[j-1].Date[:7] {
			return nil, ""
		}
	}
	i := len(events) - 1
	for i > 0 {
		recent, _ := time.Parse(time.DateOnly, events[i].Date)
		prior, _ := time.Parse(time.DateOnly, events[i-1].Date)
		if !Month(prior).AddDate(0, 1, 0).Equal(Month(recent)) || recent.Sub(prior) < 24*24*time.Hour || recent.Sub(prior) > 38*24*time.Hour {
			break
		}
		i--
	}
	if len(events)-i < 2 {
		return nil, ""
	}
	history := events[i:]
	day := last.Day()
	// 月末の短い月から次の月に移る際は、直前の月末も確認する。
	prev, _ := time.Parse(time.DateOnly, history[len(history)-2].Date)
	if last.Equal(Clamped(Month(last), 31)) && prev.Equal(Clamped(Month(prev), 31)) {
		day = 31
	}
	first := Month(last).AddDate(0, 1, 0)
	for Clamped(first, day).Before(start) {
		first = first.AddDate(0, 1, 0)
	}
	return history, Clamped(first, day).Format(time.DateOnly)
}

// SemiannualHint は連続した履歴に矛盾しない増額月の候補。1回の増額では周期は分からない。
type SemiannualHint struct {
	Month, Count   int
	Regular, Total int64
}

// DetectSemiannual は月額候補の履歴から半年ごとの増額パターンを探す。
func DetectSemiannual(history []Charge) *SemiannualHint {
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
