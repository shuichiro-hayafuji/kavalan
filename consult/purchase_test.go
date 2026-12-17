package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func spendingBook(t *testing.T) *Book {
	t.Helper()
	s := fixture()
	s.Facts = []Fact{
		{ID: "card", Category: "請求", Date: "2032-02-16", Yen: yen(-20), Confidence: "estimated"},
		{ID: "atm", Category: "ATM", Date: "2032-02-13", Yen: yen(-10), Confidence: "confirmed"},
		{ID: "charge", Category: "チャージ", Date: "2032-02-13", Yen: yen(-15), Confidence: "confirmed"},
		{ID: "salary", Category: "給与", Date: "2032-02-14", Yen: yen(30), Confidence: "confirmed"},
		{ID: "extra", Category: "臨時収入", Date: "2032-02-15", Yen: yen(12), Confidence: "estimated"},
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestPurchaseLedger(t *testing.T) {
	b := spendingBook(t)
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	start, _ := b.Snapshot().Compare(nil)
	submit := func(c PurchaseChange) Review {
		t.Helper()
		v := b.Snapshot().Version
		data, _ := json.Marshal(Intake{Version: v, Purchase: &c})
		response := request(h, "facts/review", string(data))
		var r Review
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &r) != nil || r.ID == "" || b.Snapshot().Version != v {
			t.Fatal("review", response.Code)
		}
		if _, e := b.Import(ConfirmImport{r.ID, v, "op" + v}); e != nil {
			t.Fatal(e)
		}
		return r
	}
	buy := Purchase{ID: "a", BudgetID: "s", Use: "2032-02-14", Label: "本", Method: "card", PaymentID: "card", Amount: 11}
	r := submit(PurchaseChange{Purchase: buy})
	if r.AfterLedger.Periods[0].Net != 19 || r.AfterLedger.Periods[1].Purchases != 0 || r.AfterLedger.Budgets[1].Spent != 11 {
		t.Fatal("利用日基準")
	}
	for i, method := range []string{"card", "atm", "charge"} {
		p := Purchase{ID: method, BudgetID: "f", Use: buy.Use, Label: "食品", Method: method, PaymentID: method, Amount: int64(i + 5)}
		submit(PurchaseChange{Purchase: p})
	}
	s := b.Snapshot()
	after, _ := s.Compare(nil)
	if !reflect.DeepEqual(start.Required, after.Required) {
		t.Fatal("二重出金")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/purchases", nil))
	var ledger Ledger
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ledger) != nil || ledger.Periods[0].Purchases != 29 || ledger.Periods[0].Net != 1 || ledger.Periods[1].Net != 0 || ledger.Budgets[0].Spent != 23 {
		t.Fatal("集計", w.Code)
	}
	used, due := ledger.Periods[0].Cards, ledger.Periods[1].Cards
	if used == nil || due == nil || used.Used != 16 || used.Later != 16 || used.Due != 0 || due.Due != 16 || due.Earlier != 16 || due.Used != 0 || len(due.Items) != 2 || !reflect.DeepEqual(used.Items, due.Items) || due.Items[0].Payment != "2032-02-16" || due.Items[0].Confidence != "estimated" {
		t.Fatal(used, due)
	}
	if r, e := b.ReviewFacts(Intake{Version: s.Version, Purchase: &PurchaseChange{Purchase: buy}}); e != nil || r.ID != "" {
		t.Fatal("重複", e)
	}
	buy.Amount = 13
	buy.BudgetID = "f"
	r = submit(PurchaseChange{Purchase: buy})
	if r.AfterLedger.Budgets[1].Spent != 0 || r.AfterLedger.Budgets[0].Spent != 36 {
		t.Fatal("訂正")
	}
	r = submit(PurchaseChange{Purchase: buy, Remove: true})
	if r.AfterLedger.Budgets[0].Spent != 23 || r.AfterLedger.Periods[0].Purchases != 18 {
		t.Fatal("取消")
	}
}
func TestPurchaseBounds(t *testing.T) {
	b := spendingBook(t)
	p := Purchase{"a", "s", "2032-02-14", "card", "card", "本", 12}
	review := func(p Purchase) (Review, error) {
		return b.ReviewFacts(Intake{Version: b.Snapshot().Version, Purchase: &PurchaseChange{Purchase: p}})
	}
	r, e := review(p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "one"}); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Purchase){
		func(x *Purchase) { x.ID = "dup" },
		func(x *Purchase) { x.ID = "excess"; x.Amount = 9 },
		func(x *Purchase) { x.PaymentID = "salary" },
		func(x *Purchase) { x.Method = "charge" },
		func(x *Purchase) { x.Amount = 0 },
		func(x *Purchase) { x.Use = "2032-02-15" },
		func(x *Purchase) { x.PaymentID = "missing" },
	} {
		x := p
		change(&x)
		if _, e := review(x); !errors.Is(e, ErrCandidate) {
			t.Fatal(x, e)
		}
	}
	s := b.Snapshot()
	f := s.Facts[0]
	f.Yen = yen(-8)
	if _, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: f, Evidence: Evidence{Source: "訂正"}, Select: true}}}); !errors.Is(e, ErrCandidate) {
		t.Fatal("支払額を下回る訂正", e)
	}
}
func TestPurchaseSingleCommit(t *testing.T) {
	z := privateDir(t)
	b := openTest(t, privateDir(t), z)
	p := Purchase{"a", "f", "2032-02-14", "debit", "receipt", "昼食", 12}
	r, e := b.ReviewFacts(Intake{Version: "v1", Purchase: &PurchaseChange{Purchase: p}, Rows: []Candidate{{Fact: Fact{ID: "receipt", Category: "昼食", Date: p.Use, Yen: yen(-12), Confidence: "confirmed"}, Evidence: Evidence{Source: "手入力"}, Select: true}}})
	if e != nil || r.ID == "" {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "one"}); e != nil {
		t.Fatal(e)
	}
	restored := openTest(t, privateDir(t), z)
	if !reflect.DeepEqual(b.Snapshot(), restored.Snapshot()) {
		t.Fatal("復元")
	}
}

func TestPurchaseOwnedPayment(t *testing.T) {
	b := spendingBook(t)
	p := Purchase{"a", "f", "2032-02-14", "card", "purchase/a", "昼食", 12}
	save := func(remove bool) {
		t.Helper()
		r, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Purchase: &PurchaseChange{Purchase: p, PaymentDate: "2032-02-16", Remove: remove}})
		if e != nil || r.ID == "" {
			t.Fatal(e)
		}
		if _, e := b.Import(ConfirmImport{r.ID, r.Version, "op" + r.Version}); e != nil {
			t.Fatal(e)
		}
	}
	save(false)
	p.Amount = 13
	save(false)
	l, e := b.Snapshot().Ledger()
	if e != nil || len(l.Automatic) != 1 || *l.Automatic[p.PaymentID].Yen != -13 {
		t.Fatal(e)
	}
	row := Candidate{Fact: Fact{ID: "csv/b", Category: "カード", Date: "2032-02-16", Yen: yen(-13), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "銀行"}}
	in := Intake{Version: l.Version, Rows: []Candidate{row}}
	r, e := b.ReviewFacts(in)
	if e != nil || len(r.Pairs) != 1 || r.ID != "" {
		t.Fatal(e)
	}
	in.Decisions = []Decision{{CSV: "csv/b", Scheduled: p.PaymentID, Choice: "same"}}
	r, e = b.ReviewFacts(in)
	if e != nil || r.ID == "" {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "link"}); e != nil {
		t.Fatal(e)
	}
	linked, err := b.Snapshot().Ledger()
	if err != nil || linked.Linked[p.PaymentID] != "csv/b" || linked.Periods[0].Purchases != 13 {
		t.Fatal("購入と明細の参照", err)
	}
	rolled := b.Snapshot()
	rolled.ForecastStart, rolled.AsOf, rolled.BalanceSource = "2032-02-15", "2032-02-15T09:00:00+09:00", "demo"
	history, e := rolled.Ledger()
	if e != nil || history.ForecastStart != history.Periods[1].Start || !reflect.DeepEqual(history.Periods, linked.Periods) {
		t.Fatal("基準日更新後の履歴", e)
	}
	debit := history.Periods[1].Cards
	if debit == nil || debit.Due != 13 || debit.Earlier != 13 || len(debit.Items) != 1 || debit.Items[0].Confidence != "confirmed" {
		t.Fatal(debit)
	}
	before, _ := b.Snapshot().Compare(nil)
	save(true)
	cleared, err := b.Snapshot().Ledger()
	if err != nil || len(cleared.Linked) != 0 || cleared.Periods[0].Cards != nil || cleared.Periods[1].Cards != nil {
		t.Fatal("取消後の明細参照", err)
	}
	after, _ := b.Snapshot().Compare(nil)
	s := b.Snapshot()
	if len(s.Purchases) != 0 || len(s.Facts) != 6 || len(s.linked) != 0 || !reflect.DeepEqual(before.Required.Days, after.Required.Days) {
		t.Fatal("照合後の取消")
	}
}

func TestPurchaseCapacity(t *testing.T) {
	s := splitInvoiceFixture(t)
	old := s.Purchases[0]
	s.Schedule.PostponementFees = map[string]int64{old.PaymentID: 2}
	before := clone(s)
	ledger, e := s.Ledger()
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := ledger.Capacity[old.PaymentID]; ok || ledger.Linked[old.PaymentID] != "bank" {
		t.Fatal("照合元が重複")
	}
	if got := ledger.Capacity["bank"]; got != (PaymentCapacity{Assigned: 11, Remaining: 29, Method: "card", Bill: true}) {
		t.Fatal(got)
	}
	if got := ledger.Capacity[billKey(s.Schedule.Bills[1])]; got.Assigned != 10 || got.Remaining != 0 || !got.Bill {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(s, before) {
		t.Fatal("参照で変更")
	}
	// 訂正する購入だけを戻す。継続分と延期手数料は戻さない。
	revised := old
	revised.Amount = ledger.Capacity["bank"].Remaining + old.Amount
	if _, e = s.applyPurchase(PurchaseChange{Purchase: revised}); e != nil {
		t.Fatal(e)
	}
	full, e := s.Ledger()
	if e != nil || full.Capacity["bank"].Remaining != 0 {
		t.Fatal(e, full.Capacity)
	}
	revised.Amount++
	if _, e = s.applyPurchase(PurchaseChange{Purchase: revised}); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(s.validatePurchases(), ErrCandidate) {
		t.Fatal("超過を許可")
	}
}

func TestTransferCapacity(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{
		{"p1", "f", s.Start, "charge", "charge", "見本", 2},
		{"p2", "f", s.End, "charge", "charge", "見本", 2},
	}
	s.Facts = append(s.Facts, Fact{ID: "pending", Category: "未確認", Date: s.Start, Yen: yen(-10), Confidence: "unknown"})
	b, e := s.Ledger()
	if e != nil {
		t.Fatal(e)
	}
	if b.Capacity["charge"] != (PaymentCapacity{Assigned: 4, Remaining: 11, Method: "charge"}) || b.Capacity["atm"].Remaining != 10 || len(b.Capacity) != 3 {
		t.Fatal(b.Capacity)
	}
	if _, e := s.applyPurchase(PurchaseChange{Purchase: s.Purchases[0], Remove: true}); e != nil {
		t.Fatal(e)
	}
	b, e = s.Ledger()
	if e != nil || b.Capacity["charge"].Remaining != 13 {
		t.Fatal(e, b.Capacity)
	}
	s.Purchases[0].Method = "debit"
	s.Purchases[0].PaymentID = "purchase/p2"
	s.Facts = append(s.Facts, Fact{ID: "purchase/p2", Category: "購入専用", Date: s.End, Yen: yen(-2), Confidence: "confirmed"})
	b, e = s.Ledger()
	if e != nil || b.Capacity["charge"].Remaining != 15 || b.Capacity["charge"].Method != "" || len(b.Capacity) != 3 {
		t.Fatal(e, b.Capacity)
	}
}

func TestPurchaseBillRematch(t *testing.T) {
	s := mealBillFixture(t)
	s.Purchases = nil
	key := billKey(s.Schedule.Bills[0])
	const bank = "csv/bank"
	l, err := s.Ledger()
	if err != nil || l.Linked[key] != bank || l.Capacity[bank].Remaining != 35 {
		t.Fatal("初回購入前に照合元が必要", err, l.Linked, l.Capacity)
	}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	p := Purchase{ID: "new", BudgetID: "f", Use: "2032-02-12", Label: "book", Method: "card", PaymentID: key, Amount: 12}
	mealCommit(t, b, Intake{Purchase: &PurchaseChange{Purchase: p}})
	for _, choice := range []string{"distinct", "same"} {
		v := b.Snapshot().Version
		r, e := b.ReviewMatch(MatchChange{v, Decision{CSV: bank, Scheduled: key, Choice: choice}})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = b.Import(ConfirmImport{r.ID, v, r.ID}); e != nil {
			t.Fatal(e)
		}
		saved := b.Snapshot()
		l, e = saved.Ledger()
		if e != nil || len(l.Purchases) != 1 || l.Purchases[0] != p || l.Budgets[0].Spent != s.Budgets[0].Spent+12 || l.BillOptions[0].Remaining != 23 {
			t.Fatal(choice, e, l.Purchases, l.BillOptions)
		}
		if choice == "distinct" {
			if l.Linked[key] != "" || l.Capacity[key].Remaining != 23 || l.Capacity[bank].Assigned != 0 {
				t.Fatal(l.Linked, l.Capacity)
			}
		} else if l.Linked[key] != bank || l.Capacity[bank].Remaining != 23 {
			t.Fatal(l.Linked, l.Capacity)
		}
	}
}
