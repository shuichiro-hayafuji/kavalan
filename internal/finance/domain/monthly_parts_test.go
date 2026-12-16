package domain

import (
	"reflect"
	"testing"
)

func TestMonthlyRules(t *testing.T) {
	parent := Series{ID: "monthly-x", First: "2032-02-29", Category: "合算", Yen: -7, Every: 1, Card: "card", MonthsLater: 1, PaymentDay: 15}
	parts := []MonthlyPart{{" A ", 2}, {"B", 5}}
	rows, e := MonthlyRules(parent, parts)
	if e != nil || len(rows) != 2 {
		t.Fatal(e)
	}
	for i, r := range rows {
		want := parent
		want.Category = []string{"A", "B"}[i]
		want.Yen = -parts[i].Amount
		want.ID += []string{"-part-1", "-part-2"}[i]
		if !reflect.DeepEqual(want, r) {
			t.Fatal(r)
		}
	}
	if parts[0].Category != " A " {
		t.Fatal(parts)
	}
	for _, bad := range [][]MonthlyPart{{{"only", 7}}, {{"A a", 2}, {" a　A", 5}}, {{"A", 3}, {"B", 5}}, {{"A", 1}, {"B", 5}}} {
		if rows, e := MonthlyRules(parent, bad); e != ErrSchedule || len(rows) != 0 {
			t.Fatal(rows, e)
		}
	}
}
