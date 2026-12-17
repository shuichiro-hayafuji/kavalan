package consult

import (
	"errors"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

type Query struct {
	Kind, Start, End, Category string
}
type BudgetRef = application.BudgetRef

// FactLink は今回の照会に含まれるIDだけを返す。範囲外の側は空にする。
type FactLink application.FactLink
type Selection struct {
	LedgerTotals        []LedgerTotals      `json:",omitempty"`
	BalanceDates        *BalanceDates       `json:",omitempty"`
	InvoiceComparisons  []InvoiceComparison `json:",omitempty"`
	Increases           *IncreaseReport     `json:",omitempty"`
	Stop                *StopResult         `json:",omitempty"`
	Recurring           *RecurringChange    `json:",omitempty"`
	BudgetGaps          []BudgetGap         `json:",omitempty"`
	Slots               []BudgetSlot        `json:",omitempty"`
	Spending            []SpendingSummary   `json:",omitempty"`
	BudgetPair          *BudgetPair         `json:",omitempty"`
	PolicySpans         []PolicySpan        `json:",omitempty"`
	Invoices            []InvoiceSummary    `json:",omitempty"`
	Links               []FactLink          `json:",omitempty"`
	Refs                []BudgetRef         `json:",omitempty"`
	Version, Start, End string
	Excluded            map[string]string `json:",omitempty"`
	Facts               []Fact
	Budgets             []Budget
	PolicyScopes        map[string]string `json:",omitempty"`
	Policies            map[string]string `json:",omitempty"`
	Remaining           map[string]int64  `json:",omitempty"`
}
type Preview struct {
	Version string
	Changes []Change
}

func (s Snapshot) Select(q Query) (Selection, error) {
	if err := s.validateRange(q); err != nil {
		return Selection{}, err
	}
	if !domain.FinanceQuery(q.Kind) {
		return Selection{}, errors.New("照会種別が不正です")
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	switch q.Kind {
	case "recurring_increase":
		return s.increaseQuery(q)
	case "recurring_stop":
		return s.stopQuery(q)
	case "recurring_period", "recurring_change":
		return s.recurringQuery(q)
	case "spending", "spending_period", "payment_mix", "payment_mix_period", "payment_mix_pair":
		return s.spending(q)
	case "ledger_period", "ledger_pair", "ledger_range":
		return s.ledgerQuery(q)
	case "month_ends", "period_ends", "before_paydays", "period_cash":
		return s.balanceDates(q)
	case "invoice_revision", "invoice_month_change":
		return s.invoiceComparison(q)
	case "invoices":
		invoices, err := s.invoiceSummaries(q)
		if err != nil {
			return Selection{}, err
		}
		r.Invoices = invoices
	case "estimated_income":
		r.Facts = s.estimatedIncome(q.Start, q.End, q.Category)
	case "facts":
		rows := s.factSelection(q)
		r.Excluded = rows.Excluded
		r.Facts = make([]Fact, len(rows.Facts))
		for i, f := range rows.Facts {
			r.Facts[i] = Fact(f)
		}
		for _, link := range rows.Links {
			r.Links = append(r.Links, FactLink(link))
		}
	case "budget_slots":
		slots, e := s.slots(q)
		if e == nil {
			r.BudgetGaps = s.categoryGaps(q)
		}
		r.Slots = slots
		return r, e
	case "budget_pair":
		return s.budgetPair(q)
	case "policy_period":
		return s.policyPeriod(q)
	case "budget_refs", "budgets", "policies":
		rows, err := application.BudgetQuery(q).Select(s.projectionBudgets(), s.savedPolicies(), s.since())
		if err != nil {
			return Selection{}, err
		}
		r.Policies, r.PolicyScopes, r.Remaining, r.Refs = rows.Policies, rows.PolicyScopes, rows.Remaining, rows.Refs
		if rows.Budgets != nil {
			r.Budgets = make([]Budget, len(rows.Budgets))
			for i, b := range rows.Budgets {
				r.Budgets[i] = Budget(b)
			}
		}

	default:
		return Selection{}, errors.New("照会種別が不正です")
	}
	return r, nil
}

func (s Snapshot) validateRange(q Query) error {
	if _, _, err := dates(q.Start, q.End); err != nil || q.Start < s.Start || q.End > s.End {
		return errors.New("照会期間が不正です")
	}
	return nil
}
func (s Snapshot) factSelection(q Query) application.FactSelection {
	return application.SelectFacts(s.projectionEntries(), s.linked, s.since(), q.Start, q.End, q.Category)
}
