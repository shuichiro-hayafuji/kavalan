package domain

import (
	"math"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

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
	Cards                      *CardActivity `json:",omitempty"`
	Start, End                 string
	Income, Purchases, Net     int64
	IncomeCount, PurchaseCount int
}

// PurchaseBill は銀行明細との照合後も請求の識別子を維持する。
type PurchaseBill struct {
	ID, Card, Payment string
	Remaining         int64
	Confirmed         bool
}

// LedgerTotals は利用日で集計する。支払元や品名は返さない。
type LedgerTotals struct {
	Start, End                                 string
	Income, Purchases, Net                     int64
	IncomeCount, PurchaseCount, EstimatedCount int
	Partial                                    bool
}

func (s PurchaseLedger) Totals(start, end string) (LedgerTotals, error) {
	row := LedgerTotals{Start: start, End: end}
	for _, f := range s.Facts {
		if s.Linked[f.ID] != "" || f.Date < start || f.Date > end || f.Yen == nil || *f.Yen <= 0 {
			continue
		}
		switch f.Confidence {
		case "estimated":
			row.EstimatedCount++
		case "confirmed":
			if row.Income > math.MaxInt64-*f.Yen {
				return LedgerTotals{}, ErrPurchase
			}
			row.Income += *f.Yen
			row.IncomeCount++
		}
	}
	for _, p := range s.Purchases {
		if p.Use < start || p.Use > end {
			continue
		}
		if p.Amount <= 0 || row.Purchases > math.MaxInt64-p.Amount {
			return LedgerTotals{}, ErrPurchase
		}
		row.Purchases += p.Amount
		row.PurchaseCount++
	}
	row.Net = row.Income - row.Purchases
	return row, nil
}

type PurchaseReport struct {
	BillOptions []PurchaseBill
	Capacity    map[string]PaymentCapacity
	Linked      map[string]string
	BillDates   []string
	Automatic   map[string]Fact
	Payments    []Fact
	Periods     []SpendingPeriod
}

func (s PurchaseLedger) Report(periods []forecast.Period) (PurchaseReport, error) {
	out := PurchaseReport{Capacity: map[string]PaymentCapacity{}, Automatic: map[string]Fact{}}
	if err := s.CheckAllocations(out.Capacity); err != nil {
		return PurchaseReport{}, err
	}
	// 照合済みの支払元は、実際に残高へ計上した明細を参照する。
	link := func(key string) {
		if id := s.Linked[key]; id != "" {
			if out.Linked == nil {
				out.Linked = map[string]string{}
			}
			out.Linked[key] = id
		}
	}
	for _, purchase := range s.Purchases {
		link(purchase.PaymentID)
	}
	for _, b := range s.Bills {
		out.BillDates = append(out.BillDates, b.Payment)
		id := b.Key()
		if capacity, ok := out.Capacity[PaymentID(s.Linked, id)]; ok && capacity.Bill {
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
		if f.Yen != nil && *f.Yen < 0 && f.Confidence != "unknown" && s.Linked[f.ID] == "" {
			out.Payments = append(out.Payments, f)
		}
	}
	for _, period := range periods {
		totals, err := s.Totals(period.Start, period.End)
		if err != nil {
			return PurchaseReport{}, err
		}
		row := SpendingPeriod{
			Start: totals.Start, End: totals.End, Income: totals.Income, Purchases: totals.Purchases, Net: totals.Net,
			IncomeCount: totals.IncomeCount, PurchaseCount: totals.PurchaseCount,
		}
		for _, p := range s.Purchases {
			if p.Method == "card" {
				used := p.Use >= row.Start && p.Use <= row.End
				if err := row.addCard(p, payments[PaymentID(s.Linked, p.PaymentID)], used); err != nil {
					return PurchaseReport{}, err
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
			return ErrPurchase
		}
		cards.Used += p.Amount
		if !due {
			cards.Later += p.Amount
		}
	}
	if due {
		if p.Amount > math.MaxInt64-cards.Due {
			return ErrPurchase
		}
		cards.Due += p.Amount
		if !used {
			cards.Earlier += p.Amount
		}
	}
	cards.Items = append(cards.Items, CardActivityItem{p.ID, p.Label, p.Use, payment.Date, payment.Confidence, p.Amount})
	return nil
}
