package consult

import (
	"errors"

	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

type Query struct {
	Kind, Start, End, Category string
}
type BudgetRef struct{ ID, Category string }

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
	if _, _, err := dates(q.Start, q.End); err != nil || q.Start < s.Start || q.End > s.End {
		return Selection{}, errors.New("照会期間が不正です")
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	match := func(category string) bool { return q.Category == "" || category == q.Category }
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
		rows := application.SelectFacts(s.projectionEntries(), s.linked, s.since(), q.Start, q.End, q.Category)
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
	case "budget_refs":
		if q.Start != q.End {
			return Selection{}, errors.New("予算の検索日を一つ指定してください")
		}
		for _, b := range s.Budgets {
			if match(b.Category) && b.Start <= q.Start && b.End >= q.Start {
				r.Refs = append(r.Refs, BudgetRef{b.ID, b.Category})
			}
		}
	case "budgets", "policies":
		if q.Kind == "policies" {
			if strings.TrimSpace(q.Category) == "" || q.Start != q.End || q.Start < s.since() {
				return Selection{}, errors.New("方針は費目と対象日を一つずつ指定してください")
			}
			r.Policies = map[string]string{}
			r.PolicyScopes = map[string]string{}
			r.Remaining = map[string]int64{}
		}
		r.Budgets = []Budget{}
		for _, b := range s.Budgets {
			if match(b.Category) && b.Start <= q.End && b.End >= q.Start {
				r.Budgets = append(r.Budgets, b)
				if q.Kind == "policies" {
					r.Remaining[b.ID] = b.Limit - b.Spent
					note, scope := s.policyAt(b, q.Start)
					if scope != "" {
						r.PolicyScopes[b.ID] = scope
					}
					if note != "" {
						r.Policies[b.ID] = note
					}
				}
			}
		}
	default:
		return Selection{}, errors.New("照会種別が不正です")
	}
	return r, nil
}
