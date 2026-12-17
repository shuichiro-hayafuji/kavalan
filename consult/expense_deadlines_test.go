package consult

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestExpenseDeadlinesAcrossAnchor(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-03-14", End: "2032-03-19", Opening: 80, Facts: []Fact{
		{ID: "a", Category: "入金", Date: "2032-03-15", Yen: yen(10), Confidence: "confirmed"},
		{ID: "b", Category: "出金", Date: "2032-03-16", Yen: yen(-40), Confidence: "confirmed"},
		{ID: "c", Category: "入金", Date: "2032-03-17", Yen: yen(100), Confidence: "estimated"},
		{ID: "d", Category: "出金", Date: "2032-03-18", Yen: yen(-120), Confidence: "confirmed"},
		{ID: "late", Category: "期限後", Date: "2032-03-19", Yen: yen(-400), Confidence: "confirmed"},
	}}
	before := clone(s)
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "3月18日まで、3月14日に臨時支出100円", nil)
	if e != nil || len(r.ExpensePlans) != 2 || r.ExpensePlans[0].Amount != 0 || r.ExpensePlans[1].Amount != 100 || len(r.Proposals) != 0 {
		t.Fatal(r, e)
	}
	base, plan := r.ExpensePlans[0].Plan, r.ExpensePlans[1].Plan
	want := []Deadline{{Date: "2032-03-14", Additional: 20, Cumulative: 20}, {Date: "2032-03-16", Additional: 30, Cumulative: 50}, {Date: "2032-03-18", Additional: 20, Cumulative: 70}}
	if base.Total != 0 || len(base.Deadlines) != 0 || plan.Total != 70 || !reflect.DeepEqual(plan.Deadlines, want) || len(plan.Periods) != 2 {
		t.Fatal(base, plan)
	}
	p := plan.Periods[1]
	if p.FirstGap != "2032-03-15" || p.WorstDate != "2032-03-18" || p.MaxGap != 70 || p.Additional != 50 || p.Cumulative != 70 || p.Closing != -70 {
		t.Fatal(p)
	}
	th.rememberReply("mock-expense-deadlines", r)
	var saved Reply
	if json.Unmarshal(th.retrieve(replyLookup{RequestID: "mock-expense-deadlines", Version: s.Version, Revision: r.Revision}), &saved) != nil || !reflect.DeepEqual(saved.ExpensePlans, r.ExpensePlans) {
		t.Fatal("補填期限を復元できません")
	}
	revised, e := th.Discuss(t.Context(), s, 1, "30円なら？", nil)
	if e != nil || len(revised.ExpensePlans) != 2 || revised.ExpensePlans[1].Plan.Total != 0 || len(revised.ExpensePlans[1].Plan.Deadlines) > 0 || !reflect.DeepEqual(s, before) {
		t.Fatal(revised, e)
	}
}

func TestExpenseDebitRiskAndPrivacy(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-04-05", End: "2032-04-14", Opening: 100, Facts: []Fact{{ID: "id", Category: "給与", Date: "2032-04-05", Yen: yen(50000), Confidence: "confirmed"}}}
	r, e := s.Discuss(t.Context(), "比較", cardSteps(t, firstExpense, lessExpense, `{"Answer":"現行の予算を維持します。"}`))
	if e != nil || len(r.ExpensePlans) != 3 {
		t.Fatal(r, e)
	}
	for i, v := range r.ExpensePlans {
		if v.Plan.Total != 0 || len(v.Plan.Deadlines) != 0 || v.Amount != []int64{0, 50000, 30000}[i] {
			t.Fatal(v)
		}
		if i != 0 && !reflect.DeepEqual(v.Plan.DebitRisks, []Deadline{{Date: s.Start, Additional: v.Amount - 100, Cumulative: 0}}) {
			t.Fatal(v)
		}
	}
	summary, e := s.compareExpense(expenseTrial{day: s.Start, end: s.End, amount: 50000})
	raw, err := json.Marshal(summary)
	if e != nil || err != nil {
		t.Fatal(e, err)
	}
	for _, private := range []string{"Periods", "Deadlines", "DebitRisks", "49900", "2032-04-05", "給与"} {
		if strings.Contains(string(raw), private) {
			t.Fatal(private, string(raw))
		}
	}
}
