package main

import (
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestPaymentMoveDirection(t *testing.T) {
	for _, name := range []string{"固定費", "Studio 365"} {
		s := sample()
		debit := s.Facts[0]
		debit.Category = name
		credit := debit
		credit.ID = "refund"
		n := int64(100)
		credit.Yen = &n
		unknown := credit
		unknown.ID = "unknown"
		unknown.Yen = nil
		unknown.Confidence = "unknown"
		s.Facts = []consult.Fact{credit, unknown, debit}
		for _, line := range []string{name + "の引き落としを翌月10日に変更", "3月27日の" + name + "の引落日を翌月10日に延期", name + "の支払日を4月10日に変更", name + "の支払い日を翌月10日に変更", name + "の引き落とし日を４月１０日に変更"} {
			v, e := parse(line, s.Window())
			if e != nil {
				t.Fatal(line, e)
			}
			out, e := checkedSuggestions(s, v)
			if e != nil || len(out.Options) != 0 || len(out.Rows) != 1 || out.Rows[0].Candidate.Fact.ID != debit.ID || out.Rows[0].Candidate.Fact.Date != "2032-04-10" {
				t.Fatal(line, e, len(out.Options), len(out.Rows))
			}
			for _, id := range []string{credit.ID, unknown.ID} {
				if _, e := s.Suggest(v, id); e == nil {
					t.Fatal(line, id)
				}
			}
		}
		ai, err := anchored(name+"の引落日を4月10日に変更", &fields{Category: name, Action: "update", Date: "4月10日"}, s.Window())
		if err != nil || !ai.DebitOnly {
			t.Fatal(err, ai)
		}
		v, e := parse(name+"を翌月10日に変更", s.Window())
		if e != nil {
			t.Fatal(e)
		}
		if out, e := s.Suggest(v, ""); e != nil || len(out.Options) != 3 {
			t.Fatal(e, out.Options)
		}
	}
}

func TestPaymentMoveCorrection(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	s := b.Snapshot()
	v, e := parse("3月27日の固定費の引落を翌月10日に延期", s.Window())
	if e != nil {
		t.Fatal(e)
	}
	out, e := checkedSuggestions(s, v)
	if e != nil || len(out.Rows) != 1 {
		t.Fatal(e)
	}
	row := out.Rows[0]
	c := row.Candidate
	if row.Before.Date != "2032-03-27" || c.Select || c.Fact.Date != "2032-04-10" || c.Fact.Confidence != "estimated" || *c.Fact.Yen != *row.Before.Yen {
		t.Fatal(row)
	}
	c.Select = true
	for i, day := range []string{"2032-04-10", "2032-04-16"} {
		c.Fact.Date = day
		rev, e := b.ReviewFacts(consult.Intake{Version: s.Version, Rows: []consult.Candidate{c}})
		if e != nil || rev.ID == "" {
			t.Fatal(e)
		}
		for j, d := range rev.Before.Forecast.Days {
			want := int64(0)
			if d.Date >= row.Before.Date && d.Date < day {
				want = -*c.Fact.Yen
			}
			if rev.After.Forecast.Days[j].Closing-d.Closing != want {
				t.Fatal(day, d.Date)
			}
		}
		if i == 0 {
			b.Discard(rev.ID)
			if !reflect.DeepEqual(s, b.Snapshot()) {
				t.Fatal("discard")
			}
			continue
		}
		for k := 0; k < 2; k++ {
			saved, e := b.Import(consult.ConfirmImport{ID: rev.ID, Version: rev.Version, OperationID: "commit"})
			if e != nil || saved.Count != 1 {
				t.Fatal(e)
			}
		}
	}
	after := b.Snapshot()
	if len(after.Facts) != len(s.Facts) || !reflect.DeepEqual(after.Facts[0], c.Fact) || !reflect.DeepEqual(after.Facts[1:], s.Facts[1:]) {
		t.Fatal("unexpected change")
	}
}
