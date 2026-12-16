package domain

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Series の First と Last は利用日。Last は当日を含む。
// カードでは利用月から MonthsLater か月先の PaymentDay に決済する。
type Series struct {
	ID, Category, First, Last, Card string
	Every, MonthsLater, PaymentDay  int
	Yen                             int64
	ByMonth                         map[time.Month]int64
	Exceptions                      map[string]Adjustment
}

type Adjustment struct {
	Skip    bool
	Yen     *int64
	Payment string
}

type Occurrence struct {
	Key, Category, Use, Payment, Card string
	Yen                               int64
}

// Bill の Included は、利用ごとに請求総額に含まれる正の金額。
// 一部だけ含まれる場合は差額を別の支払日に計上できる。
type Bill struct {
	Card, Payment string
	Amount        int64
	Confirmed     bool
	Included      map[string]int64
}

type BillAllocation struct {
	Occurrence
	Covered, Remaining int64
	Review             bool
}

var ErrSchedule = errors.New("繰り返し予定または請求内訳が不正です")

func Month(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func Clamped(m time.Time, day int) time.Time {
	return m.AddDate(0, 0, min(day, m.AddDate(0, 1, -1).Day())-1)
}

// Expand は利用時期と決済時期を分け、対象期間に関係する利用だけを返す。
func (rule Series) Expand(from, to time.Time) ([]Occurrence, error) {
	if from.After(to) || to.After(from.AddDate(10, 0, 0)) {
		return nil, ErrSchedule
	}
	first, err := time.Parse(time.DateOnly, rule.First)
	if err != nil || strings.TrimSpace(rule.ID) == "" || strings.TrimSpace(rule.Category) == "" || rule.Every < 1 || rule.Every > 120 || rule.MonthsLater < 0 || rule.MonthsLater > 12 {
		return nil, ErrSchedule
	}
	if rule.Card == "" && (rule.PaymentDay != 0 || rule.MonthsLater != 0) || rule.Card != "" && (rule.PaymentDay < 1 || rule.PaymentDay > 31) {
		return nil, ErrSchedule
	}
	last := to
	if rule.Last != "" {
		last, err = time.Parse(time.DateOnly, rule.Last)
		if err != nil || last.Before(first) {
			return nil, ErrSchedule
		}
	}
	for m := range rule.ByMonth {
		if m < 1 || m > 12 {
			return nil, ErrSchedule
		}
	}
	// 最初の支払いが期間に入るよう、前月以前の利用も調べる。
	begin := Month(from).AddDate(0, -rule.MonthsLater, 0)
	for key, change := range rule.Exceptions {
		use, e := time.Parse("2006-01", key)
		if e != nil || (rule.Last != "" && Clamped(use, first.Day()).After(last)) || use.Before(Month(first)) || use.After(Month(last)) || ((use.Year()-first.Year())*12+int(use.Month()-first.Month()))%rule.Every != 0 {
			return nil, ErrSchedule
		}
		if change.Skip && (change.Payment != "" || change.Yen != nil) {
			return nil, ErrSchedule
		}
		if change.Payment != "" {
			paid, e := time.Parse(time.DateOnly, change.Payment)
			if e != nil || paid.Before(Clamped(use, first.Day())) {
				return nil, ErrSchedule
			}
			if !paid.Before(from) && !paid.After(to) && use.Before(begin) {
				if use.Before(Month(from).AddDate(0, -120, 0)) {
					return nil, ErrSchedule
				}
				begin = use
			}
		}
	}
	if begin.Before(Month(first)) {
		begin = Month(first)
	}
	var result []Occurrence
	for m := begin; !m.After(to) && !m.After(last); m = m.AddDate(0, 1, 0) {
		if ((m.Year()-first.Year())*12+int(m.Month()-first.Month()))%rule.Every != 0 {
			continue
		}
		use := Clamped(m, first.Day())
		if use.After(last) || use.After(to) {
			continue
		}
		key := m.Format("2006-01")
		delta := rule.Exceptions[key]
		if delta.Skip {
			continue
		}
		value := rule.Yen
		if n, ok := rule.ByMonth[m.Month()]; ok {
			value = n
		}
		if delta.Yen != nil {
			value = *delta.Yen
		}
		if value == math.MinInt64 || value == 0 || rule.Card != "" && value > 0 {
			return nil, ErrSchedule
		}
		payment := use
		if rule.Card != "" {
			payment = Clamped(m.AddDate(0, rule.MonthsLater, 0), rule.PaymentDay)
		}
		if delta.Payment != "" {
			payment, _ = time.Parse(time.DateOnly, delta.Payment)
		}
		if payment.Before(use) || payment.Year() > 9999 {
			return nil, ErrSchedule
		}
		if payment.Before(from) || use.Before(from) && payment.After(to) {
			continue
		}
		result = append(result, Occurrence{rule.ID + "/" + key, rule.Category, use.Format(time.DateOnly), payment.Format(time.DateOnly), rule.Card, value})
	}
	return result, nil
}

// AllocateBills は請求ごとに内訳を差し引き、含めた額が不明な利用だけを保留する。
func AllocateBills(from, to time.Time, rules []Series, bills []Bill) ([]BillAllocation, error) {
	if from.After(to) || to.After(from.AddDate(10, 0, 0)) {
		return nil, ErrSchedule
	}
	start := from.Format(time.DateOnly)
	var lines []BillAllocation
	keys := map[string]int{}
	ids := map[string]bool{}
	for _, rule := range rules {
		if ids[rule.ID] {
			return nil, ErrSchedule
		}
		ids[rule.ID] = true
		rows, err := rule.Expand(from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			keys[row.Key] = len(lines)
			lines = append(lines, BillAllocation{Occurrence: row, Remaining: row.Yen})
		}
	}
	byMonth := map[string]Bill{}
	for _, b := range bills {
		_, err := time.Parse(time.DateOnly, b.Payment)
		if err != nil || strings.TrimSpace(b.Card) == "" || b.Amount < 0 || b.Payment < start {
			return nil, ErrSchedule
		}
		k := b.Card + "/" + b.Payment[:7]
		if _, dup := byMonth[k]; dup {
			return nil, ErrSchedule
		}
		byMonth[k] = b
		left := b.Amount
		for id, n := range b.Included {
			i, ok := keys[id]
			if !ok || n < 0 || n > left {
				return nil, ErrSchedule
			}
			line := &lines[i]
			if line.Card != b.Card || b.Payment < line.Use || n > -line.Remaining {
				return nil, ErrSchedule
			}
			line.Covered += n
			line.Remaining += n
			left -= n
		}
	}
	rows := len(bills)
	for i := range lines {
		line := &lines[i]
		if line.Remaining == 0 {
			continue
		}
		if b, exists := byMonth[line.Card+"/"+line.Payment[:7]]; exists {
			if _, ok := b.Included[line.Key]; !ok {
				line.Review = true
			}
		}
		rows++
	}
	if rows > 1000 || len(lines) > 1000 {
		return nil, fmt.Errorf("%w（候補は1000件まで）", ErrSchedule)
	}
	return lines, nil
}
