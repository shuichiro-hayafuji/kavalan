package consult

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// c5b4162 の利用月別の支出、請求内訳、照合先、未割当額と訂正可否を固定する。
func TestPurchaseReportParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	updated := sha256.New()
	current := json.NewEncoder(updated)
	valid := 0
	for _, anchor := range []int{1, 10, 15, 28} {
		for _, fee := range []int64{0, 1, 7, 40} {
			for _, amount := range []int64{1, 4, 9, 35, 36} {
				for _, day := range []string{"2032-02-01", "2032-02-12", "2032-02-15", "2032-02-16"} {
					s := splitInvoiceFixture(t)
					s.Anchor = anchor
					s.Purchases[0].Amount = amount
					s.Purchases[0].Use = day
					s.Budgets[0].Spent = amount
					s.Schedule.PostponementFees = map[string]int64{s.Purchases[0].PaymentID: fee}
					report, e := s.Ledger()
					if e == nil {
						valid++
					}
					plan, err := s.scheduleFor(s.Schedule)
					if err != nil {
						t.Fatal(err)
					}
					inv := s.invoices(plan, nil)
					if err := current.Encode([]any{report, fmt.Sprint(e), inv}); err != nil {
						t.Fatal(err)
					}
					original := previousReport(t, s, report)
					if err := enc.Encode([]any{original, fmt.Sprint(e), inv}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if valid == 0 || valid == 320 {
		t.Fatal(valid)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "7086180d6073cbae538ba1b9c47cc6c3cf0838c4870b237b247a1a3d8eabd5f1" {
		t.Fatal(got)
	}
	// 追加した登録件数を含む全フィールドも固定する。
	if got := fmt.Sprintf("%x", updated.Sum(nil)); got != "e6ae52f8b28aa03f8ff16fc8aea1db2113e0cec99f13f55950f899448be91c6b" {
		t.Fatal(got)
	}
}

// 追加した件数は相談用の集計と照合し、元の全項目は移行前と同じ順序で比較する。
func previousReport(t *testing.T, s Snapshot, report Ledger) any {
	t.Helper()
	type originalPeriod struct {
		Cards                  *CardActivity `json:",omitempty"`
		Start, End             string
		Income, Purchases, Net int64
	}
	original := struct {
		Ledger
		Periods []originalPeriod
	}{Ledger: report}
	for _, p := range report.Periods {
		totals, err := s.ledgerTotals(p.Start, p.End)
		if err != nil || p.IncomeCount != totals.IncomeCount || p.PurchaseCount != totals.PurchaseCount {
			t.Fatal(p, totals, err)
		}
		original.Periods = append(original.Periods, originalPeriod{p.Cards, p.Start, p.End, p.Income, p.Purchases, p.Net})
	}
	return original
}

func TestPurchaseRejectedRevisionKeepsOriginal(t *testing.T) {
	b := spendingBook(t)
	p := Purchase{ID: "buy", BudgetID: "s", Use: "2032-02-14", Label: "本", Method: "card", PaymentID: "card", Amount: 11}
	request := func(p Purchase) (Review, error) {
		return b.ReviewFacts(Intake{Version: b.Snapshot().Version, Purchase: &PurchaseChange{Purchase: p}})
	}
	r, err := request(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "create"}); err != nil {
		t.Fatal(err)
	}
	before := b.Snapshot()
	for _, amount := range []int64{0, -1, 21} {
		p.Amount = amount
		bad, err := request(p)
		if !errors.Is(err, ErrCandidate) || bad.ID != "" || !reflect.DeepEqual(before, b.Snapshot()) {
			t.Fatal(amount, err)
		}
	}
	p.Amount = 10
	fixed, err := request(p)
	if err != nil || fixed.ID == "" || fixed.AfterLedger.Budgets[1].Spent != 10 {
		t.Fatal(err)
	}
}
