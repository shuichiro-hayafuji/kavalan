package domain

import (
	"strings"
	"time"
)

type MonthlyChoice struct {
	Pattern                      string
	HighMonth                    int
	HighTotal                    int64
	Parts                        []MonthlyPart `json:",omitempty"`
	Key, Choice, First, Category string
	Amount                       int64
	MonthsLater, PaymentDay      int
	Distinct                     bool
}

// Rule は継続を選んだ場合だけ、利用額と引落条件を持つ予定を返す。
func (d MonthlyChoice) Rule(kind, source string, matched, hint bool, start, end string) (Series, error) {
	switch d.Choice {
	case "once", "cancelled":
		if d.Pattern != "" || d.HighMonth != 0 || d.HighTotal != 0 || len(d.Parts) > 0 || d.Category != "" || d.Amount != 0 || d.First != "" || d.MonthsLater != 0 || d.PaymentDay != 0 || d.Distinct {
			return Series{}, ErrSchedule
		}
	case "continue":
		if (kind == "bank" || matched) && !d.Distinct || d.Amount <= 0 || d.Amount > 999999999 || strings.TrimSpace(d.Category) == "" || d.First < start || d.First > end {
			return Series{}, ErrSchedule
		}
		byMonth, err := d.seasonalAmounts(hint)
		if err != nil {
			return Series{}, err
		}
		rule := Series{ByMonth: byMonth, ID: "monthly-" + d.Key, First: d.First, Yen: -d.Amount, Category: d.Category, Every: 1, MonthsLater: d.MonthsLater, PaymentDay: d.PaymentDay}
		if kind == "card" {
			rule.Card = source
		}
		return rule, nil
	default:
		return Series{}, ErrSchedule
	}
	return Series{}, nil
}

// 金額は加算分ではなく増額月の総額。カードでは利用月で判定し、引落日は別に計算する。
func (d MonthlyChoice) seasonalAmounts(hint bool) (map[time.Month]int64, error) {
	if d.Pattern == "semiannual" {
		if d.HighMonth < 1 || d.HighMonth > 6 || d.HighTotal <= d.Amount || d.HighTotal > 999999999 || len(d.Parts) > 0 {
			return nil, ErrSchedule
		}
		m := time.Month(d.HighMonth)
		return map[time.Month]int64{m: -d.HighTotal, m + 6: -d.HighTotal}, nil
	}
	if d.HighMonth != 0 || d.HighTotal != 0 || (d.Pattern != "fixed" && (d.Pattern != "" || hint)) {
		return nil, ErrSchedule
	}
	return nil, nil
}
