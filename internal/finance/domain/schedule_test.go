package domain

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestScheduleMonthAndBill(t *testing.T) {
	from, to, _ := Dates("2032-01-01", "2032-04-30")
	adjusted := int64(-23)
	rules := []Series{
		{ID: "direct", Category: "monthly", First: "2031-12-31", Every: 1, Yen: -13, ByMonth: map[time.Month]int64{time.January: -29}, Exceptions: map[string]Adjustment{"2032-03": {Skip: true}, "2032-04": {Yen: &adjusted}}},
		{ID: "pass", Category: "travel", First: "2031-12-31", Every: 3, Yen: -50, Card: "A", MonthsLater: 1, PaymentDay: 31, Exceptions: map[string]Adjustment{"2031-12": {Payment: "2032-02-29"}}},
		{ID: "other", Category: "service", First: "2032-02-12", Every: 12, Yen: -30, Card: "A", PaymentDay: 29},
	}
	bill := Bill{Card: "A", Payment: "2032-02-29", Amount: 75, Included: map[string]int64{"pass/2031-12": 21}}
	lines, err := AllocateBills(from, to, rules, []Bill{bill})
	if err != nil || len(lines) != 6 {
		t.Fatal(lines, err)
	}
	for i, want := range []int64{-29, -13, -23, -29, -50, -30} {
		if lines[i].Remaining != want {
			t.Fatal(i, lines[i])
		}
	}
	if lines[1].Use != "2032-02-29" || lines[2].Use != "2032-04-30" || lines[3].Payment != "2032-02-29" || lines[3].Covered != 21 || lines[3].Review || !lines[5].Review {
		t.Fatal(lines)
	}
	again, err := AllocateBills(from, to, rules, []Bill{bill})
	if err != nil || !reflect.DeepEqual(again, lines) {
		t.Fatal("mutated")
	}
	bill.Included["pass/2031-12"] = 51
	if _, err = AllocateBills(from, to, rules, []Bill{bill}); !errors.Is(err, ErrSchedule) {
		t.Fatal(err)
	}
}
