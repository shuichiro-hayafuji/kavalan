package application

import (
	"errors"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestResolveUpdate(t *testing.T) {
	cost, income := int64(-3), int64(1)
	day := 0
	row := domain.Entry{Fact: domain.Fact{ID: "a", Date: "2032-01-31", Category: "会費", Yen: &cost, Confidence: "estimated"}}
	intent := FactIntent{Category: "会費", Update: true, NextMonthDay: &day}
	resolve := func(v FactIntent, items ...domain.Entry) (domain.Fact, []domain.Fact, error) {
		return v.Resolve(items, "", "2032-01-15", "2032-03-14")
	}
	other := row
	other.ID = "b"
	other.Date = "2032-01-21"
	if _, opts, e := resolve(intent, other, row); !errors.Is(e, domain.ErrFollowingMonth) || len(opts) != 0 {
		t.Fatal(opts, e)
	}
	day = 29
	if _, opts, e := resolve(intent, other, row); e != nil || len(opts) != 2 || opts[0].ID != "b" {
		t.Fatal(opts, e)
	}
	for _, reason := range []string{"linked", "included", "managed", "confirmedCSV"} {
		blocked := row
		switch reason {
		case "linked":
			blocked.Linked = true
		case "included":
			blocked.Included = true
		case "managed":
			blocked.ID = "series/key"
		case "confirmedCSV":
			blocked.ID = "csv/key"
			blocked.Confidence = "confirmed"
		}
		f, opts, e := resolve(intent, blocked, other)
		if e != nil || len(opts) != 0 || f.Date != "2032-02-29" || f.ID != "b" {
			t.Fatal(reason, f, opts, e)
		}
	}
	for _, v := range []FactIntent{{Yen: &income}, {Yen: &cost}, {Date: "2032-02-30"}, {Confirm: true}, {NextMonthDay: &day, Yen: &cost}} {
		v.Update = true
		v.Category = "会費"
		if _, _, e := resolve(v, row); e != ErrCandidate {
			t.Fatal(v, e)
		}
	}
	if row.Date != "2032-01-31" || *row.Yen != -3 {
		t.Fatal(row)
	}
}
