package consult

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// CashEntry は計算に使った1行、または除外理由を示す。
type CashEntry struct {
	Category, Date, Confidence, Source, Reason string
	Yen                                        *int64
	Budget                                     bool
}

// 月末残高は給料日基準の期末残高と別に返す。途中で終わる月は含めない。
type MonthEnd struct {
	Date              string
	Required, Planned int64
}

// BeforePayday は入金予定の前日残高と、入金当日に出金が先行する場合の不足額。
type BeforePayday struct {
	MonthEnd
	Payday, Confidence        string
	RequiredRisk, PlannedRisk int64
}
type Overview struct {
	EstimatedIncome                 []Fact
	Anchor                          int
	PeriodEnds                      []MonthEnd
	BeforePaydays                   []BeforePayday
	MonthEnds                       []MonthEnd
	RequiredFunding, PlannedFunding FundingPlan
	Budgets                         []Budget
	Version                         string
	Balance                         Balance
	Required, Planned               forecast.Report
	Entries                         []CashEntry
}

// Cashflow は相談用の応答とは別に本人だけが読める根拠を含む。
func (s Snapshot) Cashflow() (Overview, error) {
	base, err := s.base()
	if err != nil {
		return Overview{}, err
	}
	required, err := forecast.Project(s.since(), s.End, s.Anchor, s.Opening, base, false)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{EstimatedIncome: s.estimatedIncome(s.since(), s.End, ""), Anchor: s.Anchor, Budgets: s.Budgets, Version: s.Version, Balance: basis(s), Required: required, Entries: []CashEntry{}}
	s.explain(required)
	for _, f := range s.Facts {
		o.Entries = append(o.Entries, CashEntry{Category: f.Category, Date: f.Date, Confidence: f.Confidence, Source: s.Evidence[f.ID].Source, Yen: f.Yen, Reason: required.Excluded["fact/"+f.ID]})
	}
	current, err := s.scenario(base, nil, func(b Budget, date string, amount int64) {
		e := CashEntry{Category: b.Category, Date: date, Confidence: "budget", Budget: true, Yen: &amount}
		if date < s.since() || date > s.End {
			e.Reason = "期間外"
		}
		o.Entries = append(o.Entries, e)
	})
	if err != nil {
		return Overview{}, err
	}
	for _, b := range s.Budgets {
		if n, ok := current.Undated[b.ID]; ok {
			amount := -n
			o.Entries = append(o.Entries, CashEntry{Category: b.Category, Confidence: "budget", Budget: true, Yen: &amount, Reason: "支払日未定"})
		}
	}
	o.Planned = current.Forecast
	s.explain(o.Planned)
	o.RequiredFunding = summarizeFunding(o.Required, "")
	o.PlannedFunding = summarizeFunding(o.Planned, "")
	s.addBalanceDates(&o)
	return o, nil
}

// 銀行側の費目が「振込」でも本人が給与と照合した入金は給与日として扱う。
func (s Snapshot) salaryPayments() []Fact {
	ids := map[string]bool{}
	for _, f := range s.Facts {
		if f.Category == "給与" {
			id := s.paymentID(f.ID)
			ids[id] = true
		}
	}
	var payments []Fact
	for _, f := range s.Facts {
		if ids[f.ID] && s.linked[f.ID] == "" && !s.Evidence[f.ID].Included && f.Confidence != "unknown" && f.Yen != nil && *f.Yen > 0 && f.Date >= s.since() && f.Date <= s.End {
			payments = append(payments, f)
		}
	}
	return payments
}

func (s Snapshot) addBalanceDates(o *Overview) {
	salaries := map[string]string{}
	for _, entry := range s.salaryPayments() {
		if salaries[entry.Date] != "estimated" {
			salaries[entry.Date] = entry.Confidence
		}
	}
	for i, day := range o.Required.Days {
		d, _ := time.Parse(time.DateOnly, day.Date)
		next := d.AddDate(0, 0, 1)
		balance := MonthEnd{day.Date, day.Closing, o.Planned.Days[i].Closing}
		if next.Day() == 1 {
			o.MonthEnds = append(o.MonthEnds, balance)
		}
		if next.Day() == s.Anchor {
			o.PeriodEnds = append(o.PeriodEnds, balance)
		}
		if i+1 < len(o.Required.Days) {
			payday := o.Required.Days[i+1]
			if status, ok := salaries[payday.Date]; ok {
				o.BeforePaydays = append(o.BeforePaydays, BeforePayday{balance, payday.Date, status, payday.DebitFirstGap, o.Planned.Days[i+1].DebitFirstGap})
			}
		}
	}
}
