package consult

import "testing"

func TestMonthlyPay(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14"}
	for _, tc := range []struct {
		text string
		want int64
	}{
		{"給与は毎月15日に額面10万円、手取り82000円入金", 82000},
		{"給与は毎月15日に手取り１２，３４５円", 12345},
		{"給与は毎月15日に額面100000円入金", 0},
		{"給与は毎月15日に手取り額が未定", 0},
		{"給与は毎月15日に総支給額12万円、控除額1万円", 0},
		{"給与は毎月15日に手取り10000円、4月は12000円", 0},
	} {
		q := recurringInput{"v", tc.text}
		c, e := s.recurring(q)
		if e != nil || c.Yen != tc.want || (c.Question == "") != (tc.want > 0) || tc.want > 0 && (c.Category != "給与" || c.First != "2032-03-15" || c.Every != 1) {
			t.Fatal(tc, c, e)
		}
		model, e := s.quotedRecurring(q, `{"Category":"給与","Direction":"入金","Day":"15日","Normal":"100000円"}`)
		if e != nil || model.Yen != tc.want {
			t.Fatal(model, e)
		}
	}
}
