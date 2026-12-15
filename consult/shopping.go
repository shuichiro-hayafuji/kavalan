package consult

import (
	"math"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// Shopping は購入の仮定。保存や本人の方針の上書きは行わない。
type Shopping struct {
	Version, BudgetID, Use, Payment string
	Amount                          int64
}
type Advice struct {
	PolicyScope                                                                   string `json:",omitempty"`
	DailyBeforeUse                                                                int64
	PriorGap                                                                      int64
	Category, Use, Payment, Policy                                                string
	Amount, Remaining, After, BeforePaymentBalance, PaymentBalance, DebitFirstGap int64
	FirstGap                                                                      string
	Gap                                                                           int64
	Later                                                                         *LaterPurchase
}
type LaterPurchase struct {
	PolicyScope                          string `json:",omitempty"`
	PriorGap                             int64
	Date, SalaryDate, Confidence, Policy string
	Remaining, PaymentBalance            int64
}

func (s Snapshot) trial(q Shopping) (Advice, error) {
	if q.Version != s.Version {
		return Advice{}, ErrStale
	}
	if _, _, e := dates(q.Use, q.Payment); e != nil || q.Use < s.since() || q.Payment > s.End || q.Amount <= 0 {
		return Advice{}, ErrCandidate
	}
	base, err := s.base()
	if err != nil {
		return Advice{}, err
	}
	// 利用日前の日割り額を固定し、利用日以降の残りだけを再配分する。
	var prefix []forecast.Event
	var reserved int64
	before, e := s.scenario(base, nil, func(b Budget, date string, yen int64) {
		if b.ID == q.BudgetID && b.Mode == "daily" && date < q.Use {
			reserved -= yen
			prefix = append(prefix, forecast.Event{ID: "reserved/" + date, Date: date, Yen: &yen, Budget: true})
		}
	})
	if e != nil {
		return Advice{}, e
	}
	updated := clone(s)
	var out Advice
	for i, b := range updated.Budgets {
		if b.ID != q.BudgetID || q.Use < b.Start || q.Use > b.End {
			continue
		}
		if b.Spent > math.MaxInt64-q.Amount {
			return Advice{}, ErrCandidate
		}
		if b.Mode == "daily" {
			updated.Budgets[i].Start = q.Use
			updated.Budgets[i].Limit -= reserved
		}
		updated.Budgets[i].Spent += q.Amount
		policy, scope := s.policyAt(b, q.Use)
		out = Advice{PolicyScope: scope, Category: b.Category, Use: q.Use, Payment: q.Payment, Policy: policy, Amount: q.Amount, DailyBeforeUse: reserved, Remaining: b.Limit - b.Spent - reserved, After: b.Limit - b.Spent - reserved - q.Amount}
		break
	}
	if out.Category == "" {
		return Advice{}, ErrCandidate
	}
	cost := -q.Amount
	events := append(base, prefix...)
	events = append(events, forecast.Event{ID: "trial/" + q.BudgetID, Date: q.Payment, Yen: &cost})
	after, e := updated.scenario(events, nil, nil)
	if e != nil {
		return Advice{}, e
	}
	for i, d := range after.Forecast.Days {
		if d.Date < q.Use && d.Closing < 0 {
			out.PriorGap = max(out.PriorGap, -d.Closing)
		}
		if d.Date == q.Payment {
			out.PaymentBalance = d.Closing
			out.BeforePaymentBalance = before.Forecast.Days[i].Closing
			out.DebitFirstGap = d.DebitFirstGap
		}
		if d.Date >= q.Use && d.Closing < 0 && out.FirstGap == "" {
			out.FirstGap = d.Date
			out.Gap = -d.Closing
		}
	}
	return out, nil
}

// Assess は即時払いの場合だけ、給与の翌日に同じ費目から支払えるか再計算する。
// カードの締め日を推測して別の支払日を作らない。
func (s Snapshot) Assess(q Shopping) (Advice, error) {
	out, e := s.trial(q)
	if e != nil || q.Payment != q.Use || out.FirstGap == "" && out.DebitFirstGap == 0 && out.After >= 0 {
		return out, e
	}
	for _, salary := range s.salaryPayments() {
		if salary.Date < q.Use || salary.Date >= s.End {
			continue
		}
		d, _ := time.Parse(time.DateOnly, salary.Date)
		later := d.AddDate(0, 0, 1).Format(time.DateOnly)
		if out.Later != nil && later >= out.Later.Date {
			continue
		}
		for _, b := range s.Budgets {
			if b.Category != out.Category || later < b.Start || later > b.End || b.Limit-b.Spent < q.Amount {
				continue
			}
			test, err := s.trial(Shopping{s.Version, b.ID, later, later, q.Amount})
			if err != nil || test.After < 0 || test.FirstGap != "" || test.DebitFirstGap > 0 {
				continue
			}
			out.Later = &LaterPurchase{Date: later, SalaryDate: salary.Date, Confidence: salary.Confidence, Policy: test.Policy, PolicyScope: test.PolicyScope, Remaining: test.After, PaymentBalance: test.PaymentBalance, PriorGap: test.PriorGap}
			break
		}
	}
	return out, nil
}
