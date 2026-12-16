package consult

import (
	"math"
	"strings"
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

// CardActivity は購入に割り当てた分だけを利用日と引落日の両方から見る。請求総額は足さない。
type CardActivity struct {
	Used, Due, Later, Earlier int64
	Items                     []CardActivityItem
}
type CardActivityItem struct {
	ID, Label, Use, Payment, Confidence string
	Amount                              int64
}
type SpendingPeriod struct {
	Cards                  *CardActivity `json:",omitempty"`
	Start, End             string
	Income, Purchases, Net int64
}

type PaymentCapacity = domain.PaymentCapacity

// PurchaseBill は銀行明細との照合後も請求の識別子を維持する。
type PurchaseBill struct {
	ID, Card, Payment string
	Remaining         int64
	Confirmed         bool
}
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

// 保存時の検証と購入入力画面で同じ割当額を使う。
func (s Snapshot) checkAllocations(capacity map[string]PaymentCapacity) error {
	ledger := domain.PurchaseLedger{Start: s.Start, End: s.End, Linked: s.linked, Bills: s.Schedule.Bills, Fees: s.Schedule.PostponementFees,
		Facts: make([]domain.Fact, len(s.Facts)), Budgets: make([]domain.Budget, len(s.Budgets)), Purchases: make([]domain.Purchase, len(s.Purchases))}
	for i, v := range s.Facts {
		ledger.Facts[i] = domain.Fact(v)
	}
	for i, v := range s.Budgets {
		ledger.Budgets[i] = domain.Budget(v)
	}
	for i, v := range s.Purchases {
		ledger.Purchases[i] = domain.Purchase(v)
	}
	if err := ledger.CheckAllocations(capacity); err != domain.ErrPurchase {
		return err
	}
	return ErrCandidate
}

func (s *Snapshot) applyPurchase(c PurchaseChange) (int, error) {
	p := c.Purchase
	pos := -1
	for i, old := range s.Purchases {
		if old.ID == p.ID {
			pos = i
			continue
		}
		if !c.Remove && !c.Distinct && old.Use == p.Use && old.Amount == p.Amount {
			return 0, ErrCandidate
		}
	}
	if pos < 0 && c.Remove {
		return 0, ErrCandidate
	}
	if pos >= 0 {
		old := s.Purchases[pos]
		if !c.Remove && old == p {
			return 0, nil
		}
		if c.Remove && old != p {
			return 0, ErrCandidate
		}
		for i, b := range s.Budgets {
			if b.ID == old.BudgetID {
				s.Budgets[i].Spent -= old.Amount
			}
		}
		if c.Remove {
			s.Purchases = append(s.Purchases[:pos], s.Purchases[pos+1:]...)
			return 1, nil
		}
	}
	if p.Amount <= 0 {
		return 0, ErrCandidate
	}
	for i, b := range s.Budgets {
		if b.ID == p.BudgetID {
			if b.Spent > math.MaxInt64-p.Amount {
				return 0, ErrCandidate
			}
			s.Budgets[i].Spent += p.Amount
			if pos >= 0 {
				s.Purchases[pos] = p
			} else {
				s.Purchases = append(s.Purchases, p)
			}
			return 1, nil
		}
	}
	return 0, ErrCandidate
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
	out := Ledger{Capacity: map[string]PaymentCapacity{}, ForecastStart: s.since(), Policies: s.Policies, DefaultPolicies: s.DefaultPolicies, PolicyWindows: s.PolicyWindows, Automatic: map[string]Fact{}, Version: s.Version, Purchases: s.Purchases, Budgets: append([]Budget{}, s.Budgets...)}
	if err := s.checkAllocations(out.Capacity); err != nil {
		return Ledger{}, err
	}
	// 照合済みの支払元は、実際に残高へ計上した明細を参照する。
	link := func(key string) {
		if id := s.linked[key]; id != "" {
			if out.Linked == nil {
				out.Linked = map[string]string{}
			}
			out.Linked[key] = id
		}
	}
	for _, purchase := range s.Purchases {
		link(purchase.PaymentID)
	}
	for _, b := range s.Schedule.Bills {
		out.BillDates = append(out.BillDates, b.Payment)
		id := billKey(b)
		if capacity, ok := out.Capacity[s.paymentID(id)]; ok && capacity.Bill {
			// 初回の購入でも照合先の銀行明細から元の請求を選べるようにする。
			link(id)
			out.BillOptions = append(out.BillOptions, PurchaseBill{ID: id, Card: b.Card, Payment: b.Payment, Remaining: capacity.Remaining, Confirmed: b.Confirmed})
		}
	}
	payments := make(map[string]Fact)
	for _, f := range s.Facts {
		payments[f.ID] = f
		if strings.HasPrefix(f.ID, "purchase/") {
			out.Automatic[f.ID] = f
			continue
		}
		if f.Yen != nil && *f.Yen < 0 && f.Confidence != "unknown" && s.linked[f.ID] == "" {
			out.Payments = append(out.Payments, f)
		}
	}
	for _, period := range periods {
		totals, err := s.ledgerTotals(period.Start, period.End)
		if err != nil {
			return Ledger{}, err
		}
		row := SpendingPeriod{Start: totals.Start, End: totals.End, Income: totals.Income, Purchases: totals.Purchases, Net: totals.Net}
		for _, p := range s.Purchases {
			if p.Method == "card" {
				used := p.Use >= row.Start && p.Use <= row.End
				if err := row.addCard(p, payments[s.paymentID(p.PaymentID)], used); err != nil {
					return Ledger{}, err
				}
			}
		}
		out.Periods = append(out.Periods, row)
	}
	return out, nil
}

func (row *SpendingPeriod) addCard(p Purchase, payment Fact, used bool) error {
	due := payment.Date >= row.Start && payment.Date <= row.End
	if !used && !due {
		return nil
	}
	if row.Cards == nil {
		row.Cards = &CardActivity{}
	}
	cards := row.Cards
	if used {
		if p.Amount > math.MaxInt64-cards.Used {
			return ErrCandidate
		}
		cards.Used += p.Amount
		if !due {
			cards.Later += p.Amount
		}
	}
	if due {
		if p.Amount > math.MaxInt64-cards.Due {
			return ErrCandidate
		}
		cards.Due += p.Amount
		if !used {
			cards.Earlier += p.Amount
		}
	}
	cards.Items = append(cards.Items, CardActivityItem{p.ID, p.Label, p.Use, payment.Date, payment.Confidence, p.Amount})
	return nil
}

// preparePayment は購入専用の出金のみを作成・訂正・削除する。
// CSVや請求から参照した出金には触れない。
func (s *Snapshot) preparePayment(c PurchaseChange) (int, error) {
	p := c.Purchase
	id := "purchase/" + p.ID
	pos := -1
	for i, f := range s.Facts {
		if f.ID == id {
			pos = i
			break
		}
	}
	if c.Remove || p.PaymentID != id {
		if pos < 0 {
			return 0, nil
		}
		s.Facts = append(s.Facts[:pos], s.Facts[pos+1:]...)
		delete(s.Evidence, id)
		return 1, nil
	}
	if p.Amount <= 0 {
		return 0, ErrCandidate
	}
	date, confidence := p.Use, "confirmed"
	switch p.Method {
	case "card":
		date, confidence = c.PaymentDate, "estimated"
		if len(date) != 10 {
			return 0, ErrCandidate
		}
		if !c.SeparateBill {
			for _, b := range s.Schedule.Bills {
				if len(b.Payment) != 10 {
					return 0, ErrSchedule
				}
				if b.Payment >= p.Use && b.Payment[:7] == date[:7] {
					return 0, ErrCandidate
				}
			}
		}
	case "debit":
	default:
		return 0, ErrCandidate
	}
	value := -p.Amount
	f := Fact{ID: id, Date: date, Category: p.Label, Yen: &value, Confidence: confidence}
	if pos >= 0 {
		old := s.Facts[pos]
		if samePayment(old, f) && old.Category == f.Category && old.Confidence == f.Confidence {
			return 0, nil
		}
	}
	for _, other := range s.Facts {
		if other.ID != id && samePayment(other, f) && !potentialCSV(other) && !c.Distinct {
			return 0, ErrCandidate
		}
	}
	if pos < 0 {
		s.Facts = append(s.Facts, f)
	} else {
		s.Facts[pos] = f
	}
	if s.Evidence == nil {
		s.Evidence = map[string]Evidence{}
	}
	s.Evidence[id] = Evidence{Source: "購入時の手入力"}
	return 1, nil
}
