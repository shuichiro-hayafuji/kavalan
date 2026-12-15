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
