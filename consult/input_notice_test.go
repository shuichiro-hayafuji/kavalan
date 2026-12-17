package consult

import (
	"strings"
	"testing"
)

func TestForecastInputNotice(t *testing.T) {
	const start = "2032-03-15"
	const end = "2032-04-14"
	s := Snapshot{Version: "a", Start: start, End: end, Anchor: 15, AsOf: start + "T03:00:00+09:00", BalanceSource: "test", Opening: -1}
	check := func(only, facts, budgets bool, phrase string) {
		t.Helper()
		o, e := s.Cashflow()
		if e != nil || o.PlannedAlerts.FirstClosing == nil {
			t.Fatal("不足を維持", e)
		}
		n := o.InputNotice
		if !facts && !budgets {
			if n != nil {
				t.Fatal(n)
			}
			return
		}
		if n == nil || n.BalanceOnly != only || n.CheckFacts != facts || n.CheckBudgets != budgets || !strings.Contains(n.Detail, phrase) {
			t.Fatal(n)
		}
	}
	check(true, true, true, "未設定")
	s.Facts = []Fact{{ID: "included", Category: "入金", Date: start, Yen: yen(20), Confidence: "confirmed"}, {ID: "later", Category: "対象外", Date: "2032-04-16", Yen: yen(-12), Confidence: "confirmed"}, {ID: "pending", Category: "保留", Date: end, Yen: yen(-15), Confidence: "unknown"}}
	s.Evidence = map[string]Evidence{"included": {Included: true}}
	check(true, true, true, "未設定")
	s.Budgets = []Budget{{ID: "f", Category: "食費", Start: start, End: end, Limit: 31, Mode: "unknown"}}
	check(true, true, true, "支払日が未定")
	s.Budgets[0].Mode = "daily"
	check(false, true, false, "入出金予定")
	s.Facts = append(s.Facts, Fact{ID: "salary", Category: "給与", Date: end, Yen: yen(2), Confidence: "estimated"})
	check(false, true, false, "出金予定")
	s.Facts = append(s.Facts, Fact{ID: "rent", Category: "家賃", Date: end, Yen: yen(-5), Confidence: "confirmed"})
	check(false, false, false, "")
	s.Budgets[0].End = "2032-03-31"
	check(false, false, true, "未設定の期間")
	s.Budgets[0].End = end
	s.Budgets[0].Mode = "hold"
	s.Facts = s.Facts[len(s.Facts)-1:]
	check(false, true, false, "入金予定")
}
