package input

import "testing"

func TestDayLines(t *testing.T) {
	lines := []string{"１３：００～１５：３０", "9時半から11時", "読書 １時間１５分 低", "散歩"}
	v, ok := ValidateDay(lines, LocalDay(lines))
	if !ok || len(v.Free) != 2 || v.Free[0].Start != 570 || v.Free[1].End != 930 || len(v.Activities) != 2 || v.Activities[0].Minutes != 75 || v.Activities[0].Title != "読書" || v.Activities[0].Priority != "low" || v.Activities[1].Minutes != 0 {
		t.Fatal(v)
	}
	for _, line := range []string{"10:00-09:00", "09:60-11:00", "読書 0分", "09:00-24:00", "読書 1時間90分"} {
		lines = []string{line}
		if _, ok := ValidateDay(lines, LocalDay(lines)); ok {
			t.Fatal(line)
		}
	}
}

func TestKeepActivityQuotesTogether(t *testing.T) {
	lines := []string{"読書 30分", "運動 60分 期限2032年3月19日"}
	for _, q := range []DayQuote{
		{Title: "読書", Duration: "60分", Priority: "medium"},
		{Title: "読書", Duration: "30分", Due: "2032年3月19日", Priority: "medium"},
	} {
		if _, ok := ValidateDay(lines, DayQuotes{Activities: []DayQuote{q}}); ok {
			t.Fatal(q)
		}
	}
}
