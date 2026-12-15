package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func payrollBook(t *testing.T) *consult.Book {
	t.Helper()
	s := sample()
	facts := s.Facts[:0]
	for _, f := range s.Facts {
		if f.Category != "給与" {
			facts = append(facts, f)
		}
	}
	s.Facts = facts
	b, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	r, e := b.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Rules: []consult.Series{{ID: "salary", Category: "給与", Every: 1, First: "2032-04-15", Yen: 81000}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "seed-salary"}); e != nil {
		t.Fatal(e)
	}
	return b
}

func checkPayroll(t *testing.T, b *consult.Book) {
	t.Helper()
	s := b.Snapshot()
	if len(s.Schedule.Rules) != 1 || len(s.Schedule.Rules[0].Exceptions) != 1 || s.Schedule.Rules[0].Yen != 81000 {
		t.Fatal(s.Schedule.Rules)
	}
	count := 0
	for _, f := range s.Facts {
		if f.Category != "給与" {
			continue
		}
		count++
		want := int64(81000)
		if f.Date == "2032-04-15" {
			want = 82000
		}
		if f.Yen == nil || *f.Yen != want || f.Confidence != "estimated" {
			t.Fatal(f)
		}
	}
	if count != 5 {
		t.Fatal(count)
	}
}

func TestRecurringPayInput(t *testing.T) {
	b := payrollBook(t)
	before := b.Snapshot()
	for _, ai := range []extractFunc{nil, func(context.Context, []string) (string, error) { return "[null,null]", nil }} {
		req := httptest.NewRequest("POST", "/v1/facts/lines", bytes.NewBufferString(`{"Text":"4月15日の給与は額面10万円、手取り82000円\n5月15日の給与は手取り81000円"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		extractHandler(b, ai)(w, req)
		var out groups
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Groups) != 2 {
			t.Fatal(w.Code, w.Body.String())
		}
		for i, g := range out.Groups {
			if len(g.Recurring) != 1 || len(g.Choices) != 1 || g.Choices[0].Candidate.Select {
				t.Fatal(g)
			}
			item := g.Recurring[0]
			if item.Before != 81000 || item.Amount != int64(82000-1000*i) || item.Payment != g.Choices[0].Candidate.Fact.Date || item.Use != item.Payment {
				t.Fatal(item)
			}
		}
	}
	q := consult.ScheduleInput{Version: before.Version, Single: &consult.SinglePayment{Key: "salary/2032-04", Payment: "2032-04-15", Amount: 82000}}
	r, e := b.ReviewSchedule(q)
	if e != nil || r.Single == nil || r.Single.After.Yen != 82000 || len(r.Changes) != 1 {
		t.Fatal(e, r.Single)
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("discard changed ledger")
	}
	r, e = b.ReviewSchedule(q)
	if e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if _, e = b.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "update-salary"}); e != nil {
			t.Fatal(e)
		}
	}
	checkPayroll(t, b)
	if _, e = b.ReviewSchedule(q); !errors.Is(e, consult.ErrStale) {
		t.Fatal(e)
	}
}

func TestPayTransition(t *testing.T) {
	b := payrollBook(t)
	before := b.Snapshot()
	old := before.Schedule.Rules[0]
	old.Last = "2032-06-15"
	next := consult.Series{ID: "new", Category: "給与", First: "2032-07-15", Yen: 92000, Every: 1}
	input := consult.ScheduleInput{Version: before.Version, Rules: []consult.Series{old, next}}
	review, e := b.ReviewSchedule(input)
	if e != nil {
		t.Fatal(e)
	}
	b.Discard(review.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("discard changed income")
	}
	review, e = b.ReviewSchedule(input)
	if e != nil {
		t.Fatal(e)
	}
	confirmation := consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "pay-transition"}
	for range 2 {
		if _, e = b.Import(confirmation); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = b.ReviewSchedule(input); !errors.Is(e, consult.ErrStale) {
		t.Fatal(e)
	}
	wanted := map[string]int64{"2032-04-15": 81000, "2032-05-15": 81000, "2032-06-15": 81000, "2032-07-15": 92000, "2032-08-15": 92000}
	for _, f := range b.Snapshot().Facts {
		if f.Category != "給与" {
			continue
		}
		if f.Yen == nil || *f.Yen != wanted[f.Date] || f.Confidence != "estimated" {
			t.Fatal(f)
		}
		delete(wanted, f.Date)
	}
	if len(wanted) > 0 {
		t.Fatal(wanted)
	}
}

func TestSeparateIncomeAfterSchedule(t *testing.T) {
	b := payrollBook(t)
	before := b.Snapshot()
	n := int64(82000)
	c := consult.Candidate{Fact: consult.Fact{ID: "extra", Category: "給与", Date: "2032-04-15", Yen: &n, Confidence: "estimated"}, Evidence: consult.Evidence{Source: "test"}, Select: true, Distinct: true}
	submit := func(version string, candidate consult.Candidate) consult.Review {
		t.Helper()
		r, e := b.ReviewFacts(consult.Intake{Version: version, Rows: []consult.Candidate{candidate}})
		if e != nil || len(r.Rows) != 1 {
			t.Fatal(e, r.Rows)
		}
		return r
	}
	hold := func(version string, candidate consult.Candidate, delta int64) consult.Candidate {
		t.Helper()
		r := submit(version, candidate)
		row := r.Rows[0]
		if r.ID != "" || row.Status != "review" || row.Candidate.Distinct || row.Candidate.IncomeToken == "" || len(row.RecurringIncome) != 1 || row.RecurringIncome[0].Delta != delta || row.RecurringIncome[0].Yen != 81000 {
			t.Fatal(row)
		}
		return row.Candidate
	}
	c = hold(before.Version, c, 1000)
	c.Distinct = true
	for _, change := range []func(*consult.Fact){
		func(f *consult.Fact) { f.Date = "2032-05-15" },
		func(f *consult.Fact) { f.Confidence = "confirmed" },
		func(f *consult.Fact) { f.ID = "another" },
	} {
		x := c
		change(&x.Fact)
		hold(before.Version, x, 1000)
	}
	for _, amount := range []int64{81000, 79900} {
		x := c
		x.Fact.Yen = &amount
		hold(before.Version, x, amount-81000)
	}
	r := submit(before.Version, c)
	if r.ID == "" || !r.Rows[0].Candidate.Distinct || r.Rows[0].Status != "new" {
		t.Fatal(r.Rows)
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("discard")
	}
	r = submit(before.Version, c)
	token := consult.ConfirmImport{Version: r.Version, ID: r.ID, OperationID: "extra-income"}
	for range 2 {
		if _, e := b.Import(token); e != nil {
			t.Fatal(e)
		}
	}
	after := b.Snapshot()
	if len(after.Facts) != len(before.Facts)+1 || !reflect.DeepEqual(after.Schedule, before.Schedule) {
		t.Fatal("unexpected duplicate or schedule mutation")
	}
	if _, e := b.ReviewFacts(consult.Intake{Version: before.Version, Rows: []consult.Candidate{c}}); !errors.Is(e, consult.ErrStale) {
		t.Fatal(e)
	}
	newAmount := int64(79000)
	c.Fact.Yen = &newAmount
	c = hold(after.Version, c, -2000)
	c.Distinct = true
	updated := submit(after.Version, c)
	if updated.ID == "" || updated.Rows[0].Status != "updated" || *updated.Rows[0].AmountDelta != -3000 {
		t.Fatal(updated.Rows)
	}
	if _, e := b.Import(consult.ConfirmImport{Version: after.Version, ID: updated.ID, OperationID: "edit-extra"}); e != nil {
		t.Fatal(e)
	}
	if len(b.Snapshot().Facts) != len(after.Facts) {
		t.Fatal("duplicate")
	}
}
