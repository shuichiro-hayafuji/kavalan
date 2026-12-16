package domain

import (
	"math"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type RoomPeriod struct {
	First    string
	From, To time.Time
}

func (w Window) RoomPeriod(target Budget) (RoomPeriod, error) {
	if target.ID == "" || target.End < w.Start || target.Start > w.End {
		return RoomPeriod{}, ErrChange
	}
	first, last := max(w.Start, target.Start), target.End
	switch target.Mode {
	case "daily":
	case "hold":
		last = first
	case "dated":
		first = target.Payment
		if w.Rebased {
			first = max(first, w.Start)
		}
		last = first
	default:
		return RoomPeriod{}, ErrChange
	}
	if first < w.Start || last > w.End {
		return RoomPeriod{}, ErrChange
	}
	from, to, e := Dates(first, last)
	if e != nil {
		return RoomPeriod{}, ErrChange
	}

	return RoomPeriod{first, from, to}, nil
}

type RoomLimit struct {
	Feasible              bool
	Maximum, WithinBudget int64
	Boundary              string
	CurrentTotal          int64
	CurrentDeadline       string
	MinimumTotal          int64
	Deadlines             []Deadline
	DebitRisk             *Deadline
}

// Maximum は対象費目の未使用分をゼロにしたときの、補填不要な日別残高から求める。
func (p RoomPeriod) Maximum(days []forecast.Day) (amount int64, boundary string) {
	// N日の日割りでは、k日目までの支出は floor(金額/N)*k と先頭k日分の余り。
	// 使える残高をkで割り戻し、どの日の制約も超えない最小値を採る。一括払いはN=1。
	n := int64(p.To.Sub(p.From)/(24*time.Hour)) + 1
	var k int64
	amount = math.MaxInt64
	for _, d := range days {
		if d.Date < p.First {
			continue
		}
		if k < n {
			k++
		}
		quotient, rem := d.Closing/k, d.Closing%k
		if quotient > (math.MaxInt64-rem)/n {
			continue
		}
		if capacity := quotient*n + rem; capacity < amount || capacity == amount && boundary == "" {
			amount, boundary = capacity, d.Date
		}
	}

	return amount, boundary
}

func (r *RoomLimit) CheckForecast(days []forecast.Day) error {
	r.Feasible, r.DebitRisk = false, nil
	for _, d := range days {
		if d.Closing < 0 {
			return ErrChange
		}
		if d.DebitFirstGap > 0 && r.DebitRisk == nil {
			r.DebitRisk = &Deadline{Date: d.Date, Additional: d.DebitFirstGap}
		}
	}
	r.Feasible = true
	return nil
}
