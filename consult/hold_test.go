package consult

import (
	"reflect"
	"testing"
)

func TestBudgetHold(t *testing.T) {
	s := Snapshot{Version: "v1", Start: "2032-02-13", End: "2032-02-16", Opening: 10, Anchor: 15,
		Facts: []Fact{{ID: "pay", Category: "入金", Date: "2032-02-13", Yen: yen(90), Confidence: "confirmed"}, {ID: "card", Category: "請求", Date: "2032-02-16", Yen: yen(-12), Confidence: "confirmed"}, {ID: "pending", Category: "未確認", Date: "2032-02-15", Yen: yen(-50), Confidence: "unknown"}},
		Budgets: []Budget{
			{"travel", "交通費", "2032-02-10", "2032-02-14", 40, 12, "hold", ""},
			{"food", "食費", "2032-02-13", "2032-02-16", 20, 0, "daily", ""},
			{"home", "日用品", "2032-02-13", "2032-02-14", 8, 0, "dated", "2032-02-16"},
			{"other", "雑費", "2032-02-13", "2032-02-14", 25, 0, "unknown", ""},
		},
		Purchases: []Purchase{{"p", "travel", "2032-02-14", "card", "card", "架空", 12}}}
	old := clone(s)
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	for i, want := range []int64{67, 62, 57, 32} {
		if o.Planned.Days[i].Closing != want || o.Required.Days[i].Closing != []int64{100, 100, 100, 88}[i] || o.Planned.Days[i].DebitFirstGap != 0 {
			t.Fatal(o.Planned.Days, o.Required.Days)
		}
	}
	var count int
	for _, v := range o.Entries {
		if v.Mode == "hold" {
			count++
			if !v.Budget || v.Date != s.Start || *v.Yen != -28 || v.Reason != "" {
				t.Fatal(v)
			}
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
	room, e := s.SpendingLimit(RoomRequest{s.Version, "travel"})
	if e != nil || room.Remaining != 28 || room.WithinBudget != 28 || room.Maximum != 60 || room.UndatedBudgets != 1 || room.Payment != "" || len(room.BudgetDaily) > 0 {
		t.Fatal(e, room)
	}
	a, e := s.Assess(Shopping{s.Version, "travel", s.Start, s.End, 10})
	if e != nil || a.After != 18 || a.PaymentBalance != 32 || a.BeforePaymentBalance != 32 {
		t.Fatal(e, a)
	}
	f, e := s.Funding(FundingRequest{Version: s.Version, Moves: []Deferral{{"travel", s.End, 10, 1}}})
	if e != nil || f.Proposed.Periods[0].Closing != 72 || f.Proposed.Periods[1].Closing != 31 || !reflect.DeepEqual(s, old) {
		t.Fatal(e, f)
	}
	s.Budgets[0].Payment = s.Start
	if _, e = s.Compare(nil); e == nil {
		t.Fatal("支払日との併用")
	}
}

func TestBudgetHoldAdopt(t *testing.T) {
	s := Snapshot{Version: "v1", Start: "2032-02-13", End: "2032-02-16", Anchor: 15, Opening: 50}
	backup := privateDir(t)
	b, e := OpenLocalBook(privateDir(t), backup, s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "交通費", cardSteps(t, `{"NewBudgetPreview":{"Version":"v1","Rows":[{"Category":"交通費","Start":"2032-02-13","Mode":"hold","Yen":60}]}}`, `{"Answer":"試算"}`))
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Impact.Proposed.Total != 10 || len(b.Snapshot().Budgets) != 0 {
		t.Fatal(e, r)
	}
	if _, e = b.Adopt(Choice{id, "v1", "hold", 1, 1}); e != nil {
		t.Fatal(e)
	}
	recovered := openTest(t, privateDir(t), backup).Snapshot()
	if len(recovered.Facts) != 0 || len(recovered.Budgets) != 1 || recovered.Budgets[0].Mode != "hold" || recovered.Budgets[0].Payment != "" {
		t.Fatal(recovered)
	}
	recovered.ForecastStart, recovered.AsOf, recovered.BalanceSource = "2032-02-14", "2032-02-14T09:00:00+09:00", "demo"
	recovered.Budgets[0].Spent = 25
	flow, e := recovered.Cashflow()
	if e != nil || flow.Planned.Days[0].Closing != 15 || flow.Required.Days[0].Closing != 50 {
		t.Fatal(e, flow.Planned)
	}
	recovered.Budgets[0].Spent = 65
	flow, e = recovered.Cashflow()
	if e != nil || flow.Planned.Days[0].Closing != 50 {
		t.Fatal(e, flow.Planned)
	}
}
