package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestDailyBudgetConversation(t *testing.T) {
	s := sample()
	book, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, e := book.StartThread()
	if e != nil {
		t.Fatal(e)
	}
	h := consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, simulate)
	var final consult.Reply
	for i, q := range []string{"食費を1日1,200円にしたい", "１０００円なら？", "900"} {
		body, _ := json.Marshal(map[string]any{"ThreadID": id, "Question": q, "Revision": i})
		req := httptest.NewRequest("POST", "/v1/consult/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var r consult.Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Proposals) != 1 {
			t.Fatal(q, w.Code, r.Text)
		}
		c := r.Proposals[0].Result
		if c.Daily == nil || c.Daily.Days != 31 || c.Daily.Limit != []int64{37200, 31000, 27900}[i] || c.Impact.Proposed.Total != []int64{8300, 2100, 0}[i] || !reflect.DeepEqual(book.Snapshot(), s) {
			t.Fatal(q, c.Daily, c.Impact)
		}
		final = r
	}
	if _, e := book.Adopt(consult.Choice{ThreadID: id, Revision: 1, Version: s.Version, Number: 1, OperationID: "stale"}); e != consult.ErrStale {
		t.Fatal(e)
	}
	if _, e := book.Adopt(consult.Choice{ThreadID: id, Revision: final.Revision, Version: s.Version, Number: 1, OperationID: "daily"}); e != nil {
		t.Fatal(e)
	}
	after := book.Snapshot()
	if after.Budgets[0].Limit != 27900 || !reflect.DeepEqual(after.Budgets[1:], s.Budgets[1:]) || !reflect.DeepEqual(after.Facts, s.Facts) {
		t.Fatal("unrelated changes")
	}
}

func TestDailyBudgetDates(t *testing.T) {
	s := sample()
	for _, q := range []string{"4月16日からの食費を1日1200円に", "日用品を1日120円に", "食費を1日-10円に", "食費を1日10,00円に"} {
		r, err := s.Discuss(t.Context(), q, simulate)
		if err != nil || len(r.Proposals) != 0 {
			t.Fatal(q, err)
		}
	}
	r, err := s.Discuss(t.Context(), "4月15日からの食費を1日1200円にしたら副業はいくら必要？", simulate)
	if err != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Daily.Days != 30 || r.Proposals[0].Result.Daily.Limit != 36000 {
		t.Fatal(err, r.Text)
	}
}

func TestDailyOffsetFollowUp(t *testing.T) {
	s := sample()
	book, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, e := book.StartThread()
	if e != nil {
		t.Fatal(e)
	}
	h := consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, simulate)
	for i, q := range []string{"食費を1日1,200円にして交際費で調整", "1000円なら？"} {
		body, _ := json.Marshal(map[string]any{"ThreadID": id, "Question": q, "Revision": i})
		req := httptest.NewRequest("POST", "/v1/consult/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var r consult.Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Proposals) != 1 {
			t.Fatal(q, w.Code, r.Text)
		}
		c := r.Proposals[0].Result
		if c.Daily == nil || c.Daily.Offset == nil || c.Daily.Offset.Reduction != []int64{8300, 2100}[i] || c.Impact.Proposed.Total != 0 || !reflect.DeepEqual(s, book.Snapshot()) {
			t.Fatal(q, c.Daily, c.Impact)
		}
	}
	if _, e := book.Adopt(consult.Choice{ThreadID: id, Revision: 2, Version: s.Version, Number: 1, OperationID: "offset"}); e != nil {
		t.Fatal(e)
	}
	after := book.Snapshot()
	s.Budgets[0].Limit = 31000
	s.Budgets[2].Limit = 19600
	if !reflect.DeepEqual(s.Budgets, after.Budgets) || !reflect.DeepEqual(s.Facts, after.Facts) {
		t.Fatal("wrong adoption")
	}
}
