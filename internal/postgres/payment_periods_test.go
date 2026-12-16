//go:build postgreschecks

package postgres

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"testing"
)

func TestOwnerPaymentPeriods(t *testing.T) {
	const schema = "payment_periods"
	c := database(t, schema)
	if err := Migrate(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, schema)
	charge, atm, card := int64(-15), int64(-10), int64(-8)
	seed := consult.Snapshot{Version: "fixture", AsOf: "2032-02-13T09:00:00+09:00", BalanceSource: "sample", Start: "2032-02-13", End: "2032-02-16", Anchor: 15, Opening: 100,
		Facts: []consult.Fact{
			{ID: "charge", Category: "チャージ", Date: "2032-02-13", Yen: &charge, Confidence: "estimated"},
			{ID: "atm", Category: "ATM", Date: "2032-02-13", Yen: &atm, Confidence: "confirmed"},
			{ID: "card", Category: "カード", Date: "2032-02-16", Yen: &card, Confidence: "confirmed"},
		},
		Budgets: []consult.Budget{
			{ID: "first", Category: "食費", Start: "2032-02-13", End: "2032-02-14", Limit: 20, Mode: "hold"},
			{ID: "second", Category: "食費", Start: "2032-02-15", End: "2032-02-16", Limit: 18, Mode: "hold"},
		}}
	b := openBook(t, NewLedger(pool, owner), &seed)
	apply := func(in consult.Intake, op string) {
		t.Helper()
		in.Version = b.Snapshot().Version
		r, err := b.ReviewFacts(in)
		if err != nil || r.ID == "" {
			t.Fatal(op, err, r.Pairs)
		}
		if _, err = b.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: op}); err != nil {
			t.Fatal(op, err)
		}
	}
	for _, p := range []consult.Purchase{
		{ID: "a", BudgetID: "first", Use: "2032-02-14", Method: "charge", PaymentID: "charge", Label: "パン", Amount: 4},
		{ID: "b", BudgetID: "second", Use: "2032-02-15", Method: "charge", PaymentID: "charge", Label: "牛乳", Amount: 3},
		{ID: "c", BudgetID: "second", Use: "2032-02-16", Method: "atm", PaymentID: "atm", Label: "野菜", Amount: 7},
		{ID: "d", BudgetID: "first", Use: "2032-02-14", Method: "card", PaymentID: "card", Label: "果物", Amount: 8},
	} {
		apply(consult.Intake{Purchase: &consult.PurchaseChange{Purchase: p}}, p.ID)
	}
	s := b.Snapshot()
	csv, err := s.ParseCSV(consult.CSVInput{Version: s.Version, CSV: "kind,source,id,date,yen,category,confidence,included\nbank,sample,1,2032-02-13,-15,チャージ,confirmed,false\n"})
	if err != nil || len(csv.Rows) != 1 {
		t.Fatal(err)
	}
	row := csv.Rows[0].Candidate
	row.Select = true
	in := consult.Intake{Version: s.Version, Rows: []consult.Candidate{row}}
	_, err = b.ReviewFacts(in)
	if err != consult.ErrCandidate {
		t.Fatal("基準日の反映状況が未指定", err)
	}
	in.Rows[0].BasisChoice = "pending"
	r, err := b.ReviewFacts(in)
	if err != nil || r.ID != "" || len(r.Pairs) != 1 {
		t.Fatal(err, r.Pairs)
	}
	in.Decisions = []consult.Decision{{CSV: row.Fact.ID, Scheduled: "charge", Choice: "same"}}
	apply(in, "link")
	check := func(s consult.Snapshot) {
		t.Helper()
		flow, e := s.Cashflow()
		if e != nil || len(flow.Required.Days) != 4 || len(flow.Planned.Days) != 4 {
			t.Fatal(e)
		}
		for i, want := range []int64{75, 75, 75, 67} {
			reserved := int64(8)
			if i >= 2 {
				reserved += 8
			}
			if flow.Required.Days[i].Closing != want || flow.Planned.Days[i].Closing != want-reserved {
				t.Fatal(i, flow.Required.Days, flow.Planned.Days)
			}
		}
		query := consult.Query{Kind: "payment_mix_pair", Start: "2032-02-14", End: "2032-02-14"}
		sel, e := s.Select(query)
		if e != nil || len(sel.Spending) != 2 {
			t.Fatal(e)
		}
		a, b := sel.Spending[0], sel.Spending[1]
		want := consult.TransferTotals{Charge: 15, ATM: 10, Count: 2, Later: 10, ChargeAssigned: 7, ATMAssigned: 7, ChargeUnmatched: 8, ATMUnmatched: 3}
		if a.Purchases != 12 || a.Later != 8 || b.Purchases != 10 || b.Earlier != 8 || a.Mix == nil || a.Mix.Transfers == nil || *a.Mix.Transfers != want || b.Mix == nil || b.Mix.Prior != 10 || b.Mix.Transfers != nil {
			t.Fatal(a, b, a.Mix, b.Mix)
		}
		query.Category = "食費"
		sel, e = s.Select(query)
		if e != nil || len(sel.Spending) != 2 {
			t.Fatal(e)
		}
		for i, w := range []consult.BudgetTotals{{Limit: 20, Spent: 12, Remaining: 8}, {Limit: 18, Spent: 10, Remaining: 8}} {
			m := sel.Spending[i].Mix
			if m == nil || m.Budget == nil || *m.Budget != w {
				t.Fatal(i, m)
			}
		}
	}
	check(b.Snapshot())
	pool.Close()
	check(openBook(t, NewLedger(testPool(t, schema), owner), nil).Snapshot())
}
