package pay

import "testing"

func TestExplicitNetAmount(t *testing.T) {
	for text, want := range map[string]int64{
		"額面200円、手取り150円": 150, "税引き後１，３００円": 1300, "手取り２万円": 20000,
		"額面200円": 0, "控除額50円": 0, "手取り1,00円": 0, "手取り100000万円": 0, "額面200円、手取り201円": 0,
		"手取り1\t2円": 0, "手取り１\u00a0２円": 0, "手取り1\n2円": 0,
	} {
		if got, ok := NetPayAmount(text); ok != (want > 0) || got != want {
			t.Fatal(text, got, ok)
		}
	}
}
