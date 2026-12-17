package consult

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestPaymentMix(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Facts = append(s.Facts, Fact{ID: "debit", Category: "支払", Date: "2032-02-14", Yen: yen(-2), Confidence: "confirmed"})
	s.Facts[1].Confidence = "estimated"
	s.AsOf = "2032-02-13T13:30:00+09:00"
	s.BalanceSource = "fixture"
	s.Evidence = map[string]Evidence{"charge": {Included: true, Source: "private-bank"}}
	before, e := s.Compare(nil)
	if e != nil {
		t.Fatal(e)
	}
	s.Purchases = []Purchase{
		{"private-a", "s", "2032-02-14", "charge", "charge", "品名", 4},
		{"private-b", "f", "2032-02-14", "charge", "charge", "品名", 3},
		{"private-c", "s", "2032-02-14", "atm", "atm", "品名", 5},
		{"private-d", "s", "2032-02-14", "card", "card", "品名", 8},
		{"private-e", "s", "2032-02-14", "debit", "debit", "品名", 2},
	}
	s.Budgets[1].Spent = 20
	old := clone(s)
	after, e := s.Compare(nil)
	if e != nil || !reflect.DeepEqual(before.Required, after.Required) {
		t.Fatal("二重出金", e)
	}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, `{"Query":{"Kind":"payment_mix_period","Start":"2032-02-14","End":"2032-02-14"}}`, `{"Answer":"集計しました"}`))
	if e != nil || len(r.Spending) != 1 {
		t.Fatal(e, r)
	}
	row := r.Spending[0]
	m := row.Mix
	if row.Purchases != 22 || row.Later != 8 || m == nil || m.Debit != 2 || m.Charge != 7 || m.ATM != 5 || m.Prior != 0 || m.Budget != nil || !reflect.DeepEqual(m.Transfers, &TransferTotals{Charge: 15, ATM: 10, Excluded: 15, Estimated: 10, Count: 2, ChargeAssigned: 7, ATMAssigned: 5, ChargeUnmatched: 8, ATMUnmatched: 5}) {
		t.Fatal(row, m)
	}
	filtered, e := th.Discuss(t.Context(), s, 1, "socialだけなら？", nil)
	if e != nil || len(filtered.Spending) != 1 || !filtered.LocalPreview {
		t.Fatal(e, filtered)
	}
	row = filtered.Spending[0]
	m = row.Mix
	if row.Purchases != 19 || m == nil || m.Charge != 4 || m.Transfers != nil || !reflect.DeepEqual(m.Budget, &BudgetTotals{25, 20, 5}) {
		t.Fatal(row, m)
	}
	data, _ := json.Marshal(filtered)
	for _, word := range []string{"private-", "品名", "PaymentID", "Transfers", "BudgetID"} {
		if strings.Contains(string(data), word) {
			t.Fatal(word)
		}
	}
	part, e := s.Select(Query{"payment_mix", "2032-02-14", "2032-02-16", "social"})
	if e != nil || len(part.Spending) != 2 || part.Spending[0].Mix.Prior != 9 || part.Spending[0].Mix.Budget != nil || part.Spending[1].Earlier != 8 || !reflect.DeepEqual(old, s) {
		t.Fatal(e, part)
	}
}

func TestPaymentMixOverflow(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{{"a", "f", s.Start, "charge", "charge", "見本", 1}, {"b", "f", s.Start, "atm", "atm", "見本", 1}}
	s.Facts = []Fact{{ID: "charge", Yen: yen(-math.MaxInt64), Date: s.Start}, {ID: "atm", Yen: yen(-1), Date: s.Start}}
	if _, e := paymentMix(s.paymentHistory(nil), SpendingSummary{Start: s.Start, End: s.End}, s.End); e != ErrCandidate {
		t.Fatal(e)
	}
}

func TestPaymentMixPair(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Budgets = []Budget{
		{"first", "食費", s.Start, "2032-02-14", 10, 4, "dated", "2032-02-14"},
		{"second", "食費", "2032-02-15", s.End, 20, 12, "dated", s.End},
	}
	// 同じチャージを両方の期で使い、現金は翌期に初めて使う。記録順は利用日順に限らない。
	s.Purchases = []Purchase{
		{"b", "second", "2032-02-15", "charge", "charge", "品名", 3},
		{"a", "first", "2032-02-14", "charge", "charge", "品名", 4},
		{"c", "second", s.End, "atm", "atm", "品名", 7},
		{"d", "second", s.End, "charge", "charge", "品名", 2},
	}
	flow, e := s.Compare(nil)
	if e != nil {
		t.Fatal(e)
	}
	for i, want := range []struct{ required, planned int64 }{{75, 75}, {105, 99}, {117, 111}, {97, 83}} {
		if flow.Required.Days[i].Closing != want.required || flow.Current.Forecast.Days[i].Closing != want.planned {
			t.Fatal(i, flow.Required.Days, flow.Current.Forecast.Days)
		}
	}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "2期比較", cardSteps(t, `{"Query":{"Kind":"payment_mix_pair","Start":"2032-02-14","End":"2032-02-14"}}`, `{"Answer":"集計しました"}`))
	if e != nil || len(r.Spending) != 2 {
		t.Fatal(e, r)
	}
	a, b := r.Spending[0], r.Spending[1]
	want := &TransferTotals{Charge: 15, ATM: 10, Count: 2, Later: 12, ChargeAssigned: 9, ATMAssigned: 7, ChargeUnmatched: 6, ATMUnmatched: 3}
	if a.Purchases != 4 || a.Mix.Prior != 0 || !reflect.DeepEqual(a.Mix.Transfers, want) || b.Purchases != 12 || b.Mix.Prior != 12 || b.Mix.Transfers != nil || b.Mix.Charge != 5 || b.Mix.ATM != 7 {
		t.Fatal(a, b, a.Mix, b.Mix)
	}
	filtered, e := th.Discuss(t.Context(), s, 1, "食費だけなら？", nil)
	if e != nil || len(filtered.Spending) != 2 {
		t.Fatal(e, filtered)
	}
	for i, row := range filtered.Spending {
		if row.Mix.Transfers != nil || row.Mix.Budget == nil || row.Mix.Budget.Remaining != []int64{6, 8}[i] {
			t.Fatal(row.Mix)
		}
	}
	all, e := th.Discuss(t.Context(), s, 2, "全費目で比較", nil)
	if e != nil || !reflect.DeepEqual(all.Spending, r.Spending) {
		t.Fatal(e, all)
	}
	// 指定範囲を超える購入や資金移動との関連を返さない。
	for _, tc := range []struct {
		end   string
		later int64
	}{{"2032-02-14", 0}, {"2032-02-15", 3}} {
		v, e := s.Select(Query{"payment_mix", s.Start, tc.end, ""})
		if e != nil || !reflect.DeepEqual(v.Spending[0].Mix.Transfers, &TransferTotals{Charge: 15, Count: 1, Later: tc.later, ChargeAssigned: 4 + tc.later, ChargeUnmatched: 11 - tc.later}) {
			t.Fatal(e, v)
		}
	}
	v, e := s.Select(Query{"payment_mix_pair", s.End, s.End, ""})
	if e != nil || len(v.Spending) != 1 || !reflect.DeepEqual(v.Spending[0], b) {
		t.Fatal(e, v)
	}
	if _, e = s.Select(Query{"payment_mix_pair", s.Start, s.End, ""}); e == nil {
		t.Fatal("日付が一致しない")
	}
}

func TestPaymentMixReconcile(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Facts[2].Confidence = "estimated"
	s.Purchases = []Purchase{{"a", "f", s.Start, "charge", "charge", "見本", 2}, {"b", "f", s.End, "charge", "charge", "見本", 3}}
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	before, e := s.Compare(nil)
	if e != nil {
		t.Fatal(e)
	}
	in := Intake{Version: s.Version, Rows: []Candidate{{Fact: Fact{ID: "csv/b", Category: "チャージ", Date: s.Start, Yen: yen(-15), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "銀行"}}}}
	r, e := book.ReviewFacts(in)
	if e != nil || len(r.Pairs) != 1 || r.ID != "" {
		t.Fatal(e, r.Pairs)
	}
	in.Decisions = []Decision{{CSV: "csv/b", Scheduled: "charge", Choice: "same"}}
	r, e = book.ReviewFacts(in)
	if e != nil || r.ID == "" {
		t.Fatal(e)
	}
	if _, e = book.Import(ConfirmImport{r.ID, r.Version, "link"}); e != nil {
		t.Fatal(e)
	}
	linked := book.Snapshot()
	after, e := linked.Compare(nil)
	if e != nil || !reflect.DeepEqual(before.Required.Days, after.Required.Days) {
		t.Fatal(e, after.Required.Days)
	}
	// 照合前は見込み、照合後は確定。残高更新後は出金済みとして扱う。
	for i, state := range []Snapshot{s, linked, linked} {
		want := TransferTotals{Charge: 15, Count: 1, Later: 3, ChargeAssigned: 5, ChargeUnmatched: 10}
		if i == 0 {
			want.Estimated = 15
		}
		if i == 2 {
			state.ForecastStart, state.AsOf, state.BalanceSource = "2032-02-15", "2032-02-15T09:00:00+09:00", "demo"
			want.Excluded = 15
		}
		v, e := state.Select(Query{"payment_mix_pair", s.Start, s.Start, ""})
		if e != nil || len(v.Spending) != 2 || !reflect.DeepEqual(v.Spending[0].Mix.Transfers, &want) || v.Spending[1].Mix.Prior != 3 || v.Spending[1].Mix.Transfers != nil {
			t.Fatal(i, e, v.Spending)
		}
	}
}

func TestTransferCoverage(t *testing.T) {
	s := spendingBook(t).Snapshot()
	// 移動の名目だけから、購入に使ったチャージやATM出金とは判定しない。
	q := Query{"payment_mix_pair", s.Start, s.Start, ""}
	empty, e := s.Select(q)
	if e != nil || empty.Spending[0].Mix.Transfers != nil {
		t.Fatal(e, empty)
	}
	s.Budgets = []Budget{
		{"one", "食費", s.Start, "2032-02-14", 20, 7, "daily", ""},
		{"two", "食費", "2032-02-15", s.End, 20, 8, "daily", ""},
	}
	s.Purchases = []Purchase{
		{"later", "two", s.End, "charge", "charge", "private-later", 8},
		{"first", "one", s.Start, "charge", "charge", "private-first", 7},
	}
	prior := clone(s)
	current, e := s.Select(Query{"payment_mix_period", s.Start, s.Start, ""})
	if e != nil {
		t.Fatal(e)
	}
	a := current.Spending[0].Mix.Transfers
	if a == nil || a.Count != 1 || a.ChargeAssigned != 7 || a.ChargeUnmatched != 8 || a.Later != 0 || a.ATM != 0 {
		t.Fatal(a)
	}
	whole, e := s.Select(q)
	if e != nil {
		t.Fatal(e)
	}
	v := whole.Spending[0].Mix.Transfers
	if v == nil || v.Count != 1 || v.ChargeAssigned != 15 || v.ChargeUnmatched != 0 || v.Later != 8 || whole.Spending[1].Mix.Transfers != nil || whole.Spending[1].Mix.Prior != 8 {
		t.Fatal(v)
	}
	raw, _ := json.Marshal(whole)
	if strings.Contains(string(raw), "private") || !strings.Contains(string(raw), `"ChargeUnmatched":0`) || !reflect.DeepEqual(s, prior) {
		t.Fatal(string(raw))
	}
}
