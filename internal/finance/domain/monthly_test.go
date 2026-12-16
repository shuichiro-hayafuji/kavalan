package domain

import (
	"reflect"
	"testing"
)

func TestMonthlyPatterns(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input []Charge
		want  []MonthlyPattern
	}{
		{"month end", []Charge{{"2032-02-29", 8}, {"2032-01-31", 7}}, []MonthlyPattern{{0, "2032-03-31", []int{1, 0}}}},
		{"gap", []Charge{{"2031-12-31", 7}, {"2032-02-29", 7}}, nil},
		{"missing early", []Charge{{"2031-11-30", 7}, {"2032-01-31", 7}, {"2032-02-29", 7}}, []MonthlyPattern{{0, "2032-03-31", []int{1, 2}}}},
		{"duplicate", []Charge{{"2032-01-31", 7}, {"2032-01-31", 7}, {"2032-02-29", 7}}, []MonthlyPattern{{7, "", []int{0, 1, 2}}}},
		{"separate", []Charge{{"2032-01-31", 7}, {"2032-02-29", 7}, {"2032-01-15", 8}, {"2032-02-15", 8}}, []MonthlyPattern{{8, "2032-03-15", []int{2, 3}}, {7, "2032-03-31", []int{0, 1}}}},
		{"future", []Charge{{"2032-02-29", 7}, {"2032-03-31", 7}}, nil},
	} {
		before := append([]Charge(nil), tt.input...)
		got, err := MonthlyPatterns(tt.input, "2032-03-01")
		if err != nil || !reflect.DeepEqual(tt.input, before) || !reflect.DeepEqual(got, tt.want) {
			t.Fatal(tt.name, got, err)
		}
	}
	if _, err := MonthlyPatterns([]Charge{{"bad", 5}}, "2032-03-01"); err != ErrSchedule {
		t.Fatal(err)
	}
}
