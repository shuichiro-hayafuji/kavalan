package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// CashEntry は計算に使った1行、または除外理由を示す。
type CashEntry struct {
	PendingKind                                string       `json:",omitempty"`
	PendingID                                  string       `json:",omitempty"`
	Invoice                                    *CashInvoice `json:",omitempty"`
	CorrectionKey                              string       `json:",omitempty"`
	Mode                                       string       `json:",omitempty"`
	Category, Date, Confidence, Source, Reason string
	Yen                                        *int64
	Budget                                     bool
}

type MonthEnd = domain.MonthEnd
type BeforePayday = domain.BeforePayday

// DailyImpact の出金と予算は負の円額。補填の試算は残高に含めない。
type DailyImpact struct {
	RequiredOpening, PlannedOpening int64
	Income, Expense, Allocation     int64
	BeforeAllocation                int64
	RequiredPrior, PlannedPrior     int64
}

// CashAlerts は日末の補填期限と、入出金の順序だけで必要になる事前準備を区別する。
type CashAlerts struct {
	FirstClosing *forecast.Day
	FirstDebit   *forecast.Day
}

func cashAlerts(days []forecast.Day) CashAlerts {
	var a CashAlerts
	for i := range days {
		d := &days[i]
		if a.FirstClosing == nil && d.Closing < 0 {
			a.FirstClosing = d
		}
		if a.FirstDebit == nil && d.DebitFirstGap > 0 {
			a.FirstDebit = d
		}
		if a.FirstClosing != nil && a.FirstDebit != nil {
			break
		}
	}
	return a
}

type Overview struct {
	PeriodBalances                  map[string]PeriodBalance
	InputNotice                     *InputNotice       `json:",omitempty"`
	AwaitingExpenses                *ExpenseComparison `json:",omitempty"`
	AwaitingUnavailable             bool               `json:",omitempty"`
	Pending                         *PendingSummary    `json:",omitempty"`
	BudgetGaps                      []BudgetGap        `json:",omitempty"`
	CardRisk                        *CardRisk          `json:",omitempty"`
	WithoutIncome                   *IncomeComparison  `json:",omitempty"`
	RequiredAlerts, PlannedAlerts   CashAlerts
	Impact                          map[string]DailyImpact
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
	required, err := s.required(base)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Pending: s.pendingSummary(), EstimatedIncome: s.estimatedIncome(s.since(), s.End, ""), Anchor: s.Anchor, Budgets: append([]Budget{}, s.Budgets...), Version: s.Version, Balance: basis(s), Required: required, Entries: []CashEntry{}}
	o.BudgetGaps = s.budgetGaps()
	s.explain(required)
	editable := map[string]Allocation{}
	var invoices map[string]*CashInvoice
	var schedule Schedule
	if len(s.Schedule.Rules)+len(s.Schedule.Bills) > 0 {
		plan, err := s.scheduleFor(s.Schedule)
		if err != nil {
			return Overview{}, err
		}
		schedule = plan
		invoices = s.invoices(plan, required.Excluded)
		for _, line := range plan.Lines {
			if !line.Review && line.Covered == 0 && line.Payment >= s.since() && line.Payment <= s.End {
				editable["series/"+line.Key] = line
			}
		}
	}
	for _, f := range s.Facts {
		entry := CashEntry{Category: f.Category, Date: f.Date, Confidence: f.Confidence, Source: s.Evidence[f.ID].Source, Yen: f.Yen, Reason: required.Excluded["fact/"+f.ID]}
		if s.roomUnknown(f) {
			entry.PendingKind = pendingKind(f)
		}
		if s.editablePending(f) {
			entry.PendingID = f.ID
		}
		if inv := invoices[f.ID]; inv != nil && inv.Payment == f.Date && f.Yen != nil && *f.Yen == -inv.Total && entry.Reason == "" {
			entry.Invoice = inv
		}
		if line, ok := editable[f.ID]; ok && entry.Reason == "" && f.Confidence == "estimated" &&
			f.Date == line.Payment && f.Category == line.Category && f.Yen != nil && *f.Yen == line.Yen &&
			s.linked[f.ID] == "" && !s.Evidence[f.ID].Included {
			entry.CorrectionKey = line.Key
		}
		o.Entries = append(o.Entries, entry)
	}
	current, err := s.scenario(base, nil, func(b Budget, date string, amount int64) {
		e := CashEntry{Mode: b.Mode, Category: b.Category, Date: date, Confidence: "budget", Budget: true, Yen: &amount}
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
	o.RequiredAlerts = cashAlerts(o.Required.Days)
	o.PlannedAlerts = cashAlerts(o.Planned.Days)
	o.RequiredFunding = summarizeFunding(o.Required, "")
	o.PlannedFunding = summarizeFunding(o.Planned, "")
	if err := s.addBalanceDates(&o); err != nil {
		return Overview{}, err
	}
	o.buildImpact(s.Opening)
	o.PeriodBalances = o.periodBalances(s.since(), s.End, true)
	o.InputNotice = o.inputNotice(len(current.Undated) > 0)
	// 支出の試算だけで使う複製にカード分、単発分の順で追加する。
	expenseEvents := append([]forecast.Event(nil), base...)
	o.CardRisk, err = s.cardRisk(expenseEvents, o, schedule)
	if err != nil {
		return Overview{}, err
	}
	// 仮の支出が計算可能な範囲を超えても通常の資金繰りは返す。
	o.AwaitingExpenses, err = s.awaitingExpenses(expenseEvents, o)
	o.AwaitingUnavailable = err != nil
	if len(o.EstimatedIncome) > 0 {
		o.WithoutIncome, err = s.withoutIncome(base, o)
		if err != nil {
			return Overview{}, err
		}
	}
	return o, nil
}

// 銀行側の費目が「振込」でも本人が給与と照合した入金は給与日として扱う。
func (s Snapshot) salaryPayments() []Fact {
	var payments []Fact
	for _, f := range s.projectionWindow().SalaryPayments(s.projectionEntries(), s.linked) {
		payments = append(payments, Fact(f))
	}
	return payments
}

func (s Snapshot) addBalanceDates(o *Overview) error {
	dates, err := s.projectionWindow().Closings(s.projectionEntries(), s.linked, o.Required.Days, o.Planned.Days)
	o.MonthEnds, o.PeriodEnds, o.BeforePaydays = dates.MonthEnds, dates.PeriodEnds, dates.BeforePaydays
	return err
}

// buildImpact は予測と同じ計上行を使う。期をまたいでも前日までの必要額は引き継ぐ。
func (o *Overview) buildImpact(opening int64) {
	o.Impact = make(map[string]DailyImpact, len(o.Planned.Days))
	for _, entry := range o.Entries {
		if entry.Reason != "" || entry.Yen == nil {
			continue
		}
		d := o.Impact[entry.Date]
		switch {
		case entry.Budget:
			d.Allocation += *entry.Yen
		case *entry.Yen > 0:
			d.Income += *entry.Yen
		default:
			d.Expense += *entry.Yen
		}
		o.Impact[entry.Date] = d
	}
	required, planned := opening, opening
	var requiredPrior, plannedPrior int64
	for i, p := range o.Planned.Days {
		r := o.Required.Days[i]
		d := o.Impact[p.Date]
		d.RequiredOpening, d.PlannedOpening = required, planned
		d.RequiredPrior, d.PlannedPrior = requiredPrior, plannedPrior
		// 前日までの予算を含めたまま、今日の予算のみを差し引く前の残高。
		d.BeforeAllocation = p.Closing - d.Allocation
		o.Impact[p.Date] = d
		required, planned = r.Closing, p.Closing
		requiredPrior += r.Additional
		plannedPrior += p.Additional
	}
}
