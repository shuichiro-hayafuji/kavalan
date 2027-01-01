package domain

import (
	"errors"
	"math"
	"strings"
	"time"
)

// Purchase は利用実績。口座の入出金は PaymentID で参照するだけで再計上しない。
type Purchase struct {
	ID, BudgetID, Use, Method, PaymentID, Label string
	Amount                                      int64
}

// PaymentCapacity は登録済み出金に割り当てられる額。口座や現金の残高とは別に扱う。
type PaymentCapacity struct {
	Assigned, Remaining int64
	Method              string
	Bill                bool
}

type PurchaseLedger struct {
	Start, End      string
	Facts           []Fact
	Budgets         []Budget
	Purchases       []Purchase
	Bills           []Bill
	Fees            map[string]int64
	PendingPayments map[string]int
	Linked          map[string]string
}

var ErrPurchase = errors.New("購入と支払元の割り当てを確認してください")

func PaymentID(links map[string]string, id string) string {
	if linked := links[id]; linked != "" {
		return linked
	}
	return id
}

// CheckAllocations は購入額の合計が費目実績と支払額を超えないことを確認する。
// 手数料と既に請求に含まれる引き落としを先に確保する。
func (s PurchaseLedger) CheckAllocations(capacity map[string]PaymentCapacity) error {
	payments := map[string]Fact{}
	for _, f := range s.Facts {
		payments[f.ID] = f
	}
	budgets := map[string]Budget{}
	for _, b := range s.Budgets {
		budgets[b.ID] = b
	}
	used, spent := map[string]int64{}, map[string]int64{}
	seen := map[string]bool{}
	methods := map[string]string{}
	bills := map[string]bool{}
	for _, bill := range s.Bills {
		key := bill.Key()
		if key == "" {
			return ErrSchedule
		}
		id := PaymentID(s.Linked, key)
		methods[id] = "card"
		bills[id] = true
		fee := s.Fees[key]
		if fee < 0 || fee > bill.Amount {
			return ErrSchedule
		}
		used[id] += fee
		for _, n := range bill.Included {
			if n < 0 || n > bill.Amount-used[id] {
				return ErrSchedule
			}
			used[id] += n
		}
	}
	for _, p := range s.Purchases {
		b, ok := budgets[p.BudgetID]
		if strings.HasPrefix(p.PaymentID, "purchase/") && p.PaymentID != "purchase/"+p.ID {
			return ErrPurchase
		}
		if !ok || strings.TrimSpace(p.ID) == "" || seen[p.ID] || strings.TrimSpace(p.Label) == "" || p.Amount <= 0 || p.Use < b.Start || p.Use > b.End || p.Use < s.Start || p.Use > s.End || p.Amount > b.Spent-spent[b.ID] {
			return ErrPurchase
		}
		if _, err := time.Parse(time.DateOnly, p.Use); err != nil {
			return ErrPurchase
		}
		seen[p.ID] = true
		spent[b.ID] += p.Amount
		id := PaymentID(s.Linked, p.PaymentID)
		f, ok := payments[id]
		if !ok || f.Yen == nil || *f.Yen >= 0 || *f.Yen == math.MinInt64 || f.Confidence == "unknown" || p.Amount > -*f.Yen-used[id] {
			return ErrPurchase
		}
		if method := methods[id]; method != "" && method != p.Method {
			return ErrPurchase
		}
		methods[id] = p.Method
		used[id] += p.Amount
		switch p.Method {
		case "debit":
			if f.Date != p.Use {
				return ErrPurchase
			}
		case "card":
			if f.Date < p.Use {
				return ErrPurchase
			}
		case "charge", "atm":
			if f.Date > p.Use {
				return ErrPurchase
			}
		default:
			return ErrPurchase
		}
	}
	if capacity != nil {
		for _, f := range s.Facts {
			if strings.HasPrefix(f.ID, "purchase/") || f.Yen == nil || *f.Yen >= 0 || f.Confidence == "unknown" || s.Linked[f.ID] != "" {
				continue
			}
			if *f.Yen == math.MinInt64 || used[f.ID] > -*f.Yen {
				return ErrPurchase
			}
			capacity[f.ID] = PaymentCapacity{Assigned: used[f.ID], Remaining: -*f.Yen - used[f.ID], Method: methods[f.ID], Bill: bills[f.ID]}
		}
	}
	return nil
}
