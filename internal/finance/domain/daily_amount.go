package domain

import (
	"math"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func (b Budget) RemainingLimit(remaining int64) (int64, error) {
	if b.Spent < 0 || remaining < 0 || remaining > math.MaxInt64-b.Spent {
		return 0, ErrChange
	}
	return b.Spent + remaining, nil
}

// DailyLimit は残高の基準日から予算の最終日までを含め、利用済み額を一度だけ足す。
func (w Window) DailyLimit(b Budget, rate int64) (days, limit int64, err error) {
	if b.Mode != "daily" || b.End > w.End || rate < 0 {
		return 0, 0, ErrChange
	}
	from, to, e := Dates(max(b.Start, w.Start), b.End)
	if e != nil {
		return 0, 0, ErrChange
	}
	days = int64(to.Sub(from)/(24*time.Hour)) + 1
	if rate > math.MaxInt64/days {
		return 0, 0, ErrChange
	}
	limit, err = b.RemainingLimit(rate * days)
	if err != nil {
		return 0, 0, err
	}
	return days, limit, nil
}

type Offset struct {
	Payment                  string
	BeforePayment, Reduction int64
}

// OffsetBudget は同じ期間の一括払いを減らして補える不足額を求める。
// 支払日より前の不足と、すでに使った分は減額の対象から外す。
func (w Window) OffsetBudget(daily, b Budget, days []forecast.Day, need int64) (Offset, error) {
	if daily.Mode != "daily" || b.Mode != "dated" || b.Start != daily.Start || b.End != daily.End ||
		b.Payment < b.Start || b.Payment > w.End || (b.Payment < w.Start && !w.Rebased) ||
		b.Limit < 0 || b.Spent < 0 || need < 0 {
		return Offset{}, ErrChange
	}
	o := Offset{Payment: max(b.Payment, w.Start)}
	for _, day := range days {
		if day.Date >= o.Payment {
			break
		}
		if day.Additional < 0 || day.Additional > need-o.BeforePayment {
			return Offset{}, ErrChange
		}
		o.BeforePayment += day.Additional
	}
	o.Reduction = min(max(0, b.Limit-b.Spent), need-o.BeforePayment)
	return o, nil
}
