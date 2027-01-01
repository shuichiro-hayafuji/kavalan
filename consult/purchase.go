package consult

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Purchase domain.Purchase

type PurchaseChange struct {
	SeparateBill bool
	PaymentDate  string
	Purchase     Purchase
	Distinct     bool
	Remove       bool
}

type CardActivity = domain.CardActivity
type CardActivityItem = domain.CardActivityItem
type SpendingPeriod = domain.SpendingPeriod
type PaymentCapacity = domain.PaymentCapacity
type PurchaseBill = domain.PurchaseBill
type Ledger struct {
	BillOptions     []PurchaseBill             `json:",omitempty"`
	Capacity        map[string]PaymentCapacity `json:",omitempty"`
	ForecastStart   string
	Linked          map[string]string `json:",omitempty"`
	DefaultPolicies map[string]string `json:",omitempty"`
	PolicyWindows   []PolicyWindow    `json:",omitempty"`
	Policies        map[string]string
	BillDates       []string
	Automatic       map[string]Fact
	Version         string
	Purchases       []Purchase
	Payments        []Fact
	Budgets         []Budget
	Periods         []SpendingPeriod
}

func (s Snapshot) paymentID(id string) string {
	return domain.PaymentID(s.linked, id)
}

func (s Snapshot) validatePurchases() error {
	if len(s.Purchases) == 0 && len(s.Schedule.PostponementFees) == 0 {
		return nil
	}
	return s.checkAllocations(nil)
}

func (s Snapshot) purchaseLedger() domain.PurchaseLedger {
	return domain.PurchaseLedger{Start: s.Start, End: s.End, Linked: s.linked, Bills: s.Schedule.Bills, Fees: s.Schedule.PostponementFees, PendingPayments: s.Schedule.PendingPayments, Facts: s.Facts, Budgets: s.projectionBudgets(), Purchases: s.projectionPurchases()}
}

func purchaseError(err error) error {
	if err == domain.ErrPurchase {
		return ErrCandidate
	}
	return err
}

func (s Snapshot) checkAllocations(capacity map[string]PaymentCapacity) error {
	return purchaseError(s.purchaseLedger().CheckAllocations(capacity))
}

func (c PurchaseChange) change() domain.PurchaseChange {
	return domain.PurchaseChange{Purchase: domain.Purchase(c.Purchase), Remove: c.Remove, Distinct: c.Distinct, SeparateBill: c.SeparateBill, PaymentDate: c.PaymentDate}
}

func (s *Snapshot) applyPurchase(c PurchaseChange) (int, error) {
	ledger := s.purchaseLedger()
	n, e := ledger.ApplyPurchase(c.change())
	for i, b := range ledger.Budgets {
		s.Budgets[i].Spent = b.Spent
	}
	if e != nil || n == 0 {
		return n, purchaseError(e)
	}
	s.Purchases = make([]Purchase, len(ledger.Purchases))
	for i, p := range ledger.Purchases {
		s.Purchases[i] = Purchase(p)
	}
	return n, nil
}

func (s Snapshot) ledgerPeriods() ([]forecast.Period, error) {
	result, err := s.Compare(nil)
	if err != nil {
		return nil, err
	}
	periods := result.Current.Forecast.Periods
	if s.since() != s.Start {
		from, e := time.Parse(time.DateOnly, s.Start)
		to, err := time.Parse(time.DateOnly, s.End)
		if e != nil || err != nil || from.After(to) || to.After(from.AddDate(10, 0, 0)) {
			return nil, ErrCandidate
		}
		periods = nil
		for !from.After(to) {
			next := clamped(month(from), s.Anchor)
			if !next.After(from) {
				next = next.AddDate(0, 1, 0)
			}
			periods = append(periods, forecast.Period{Start: from.Format(time.DateOnly), End: min(s.End, next.AddDate(0, 0, -1).Format(time.DateOnly))})
			from = next
		}
	}
	return periods, nil
}

// Ledger の収支は確定入金と登録した購入だけ。支払いや資金移動は口座残高にのみ反映する。
func (s Snapshot) Ledger() (Ledger, error) {
	periods, err := s.ledgerPeriods()
	if err != nil {
		return Ledger{}, err
	}

	report, err := s.purchaseLedger().Report(periods)
	if err != nil {
		return Ledger{}, purchaseError(err)
	}
	return Ledger{Capacity: report.Capacity,
		ForecastStart: s.since(), Policies: s.Policies, DefaultPolicies: s.DefaultPolicies, PolicyWindows: s.PolicyWindows,
		Automatic: report.Automatic, Version: s.Version, Purchases: s.Purchases, Budgets: append([]Budget{}, s.Budgets...), Linked: report.Linked,
		BillOptions: report.BillOptions, BillDates: report.BillDates, Payments: report.Payments, Periods: report.Periods}, nil
}

func (s *Snapshot) preparePayment(c PurchaseChange) (int, error) {
	ledger := s.purchaseLedger()
	n, e := ledger.PreparePayment(c.change())
	if e != nil || n == 0 {
		return n, purchaseError(e)
	}
	s.Facts = ledger.Facts
	id := "purchase/" + c.Purchase.ID
	if c.Remove || c.Purchase.PaymentID != id {
		delete(s.Evidence, id)
	} else {
		if s.Evidence == nil {
			s.Evidence = map[string]Evidence{}
		}
		s.Evidence[id] = Evidence{Source: "購入時の手入力"}
	}
	return n, nil
}

// 購入画面では、記録時と同じ版の予算を使う。
type purchaseView struct {
	Ledger
	MealBudgets []domain.MealBudget
}

func (s Snapshot) purchaseView() (purchaseView, error) {
	ledger, err := s.Ledger()
	if err != nil {
		return purchaseView{}, err
	}
	return purchaseView{Ledger: ledger, MealBudgets: domain.MealBudgets(s.projectionBudgets())}, nil
}
