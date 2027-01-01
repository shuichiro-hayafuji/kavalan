package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

type candidateFixture struct {
	ownerPlan
	grant  uint64
	calls  int
	rotate bool
}

func (f *candidateFixture) Grant() uint64 { return f.grant }
func (f *candidateFixture) ExtractDay(_ context.Context, g uint64, lines []string) (string, error) {
	f.calls++
	if g != 7 || len(lines) != 1 || lines[0] != "読書 30分" {
		return "", consult.ErrUnauthorized
	}
	if f.rotate {
		f.grant++
	}
	return `{"Activities":[{"Title":"読書","Duration":"30分","Priority":"medium"}]}`, nil
}
func (f *candidateFixture) ExtractTask(_ context.Context, g uint64, lines []string) (string, error) {
	f.calls++
	if g != 7 || len(lines) != 1 || lines[0] != "読書" {
		return "", consult.ErrUnauthorized
	}
	return `{"Intent":"task","Title":"読書"}`, nil
}
func TestOwnerCandidates(t *testing.T) {
	b, err := consult.NewBook(consult.Snapshot{Version: "sample", Start: "2032-01-01", End: "2032-01-31", Anchor: 1})
	if err != nil {
		t.Fatal(err)
	}
	f := &candidateFixture{}
	mux := http.NewServeMux()
	mountCandidates(mux, func(context.Context) ownerPlan { return f })
	var h http.Handler = mux
	send := func(path, body string, code int, headers ...string) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/day/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		for _, v := range headers {
			r.Header.Add("X-Kavalan-Plan", v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code || code != 200 && strings.Contains(w.Body.String(), "読書") {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const day = `{"Text":"読書 30分"}`
	const task = `{"Text":"読書"}`
	d := send("lines", day, 200)
	a := send("task-line", task, 200)
	send("task-line", task, 409, "chatgpt")
	send("extract", day, 401, "chatgpt")
	f.grant = 7
	send("extract", day, 409)
	send("task-extract", task, 409, "api")
	send("extract", day, 409, "chatgpt", "chatgpt")
	send("extract", `{"Text":"読書","Confirm":true}`, 400, "chatgpt")
	send("task-extract", day+task, 400, "chatgpt")
	if f.calls != 0 {
		t.Fatal(f.calls)
	}
	if send("extract", day, 200, "chatgpt") != d || send("task-extract", task, 200, "chatgpt") != a {
		t.Fatal("candidate mismatch")
	}
	f.rotate = true
	send("extract", day, 401, "chatgpt")
	if f.calls != 3 {
		t.Fatal(f.calls)
	}
	h = records(b, nil, nil, connections{})
	send("extract", day, 404, "chatgpt")
	send("task-extract", task, 404, "chatgpt")
	if send("lines", day, 200) != d || send("task-line", task, 200) != a {
		t.Fatal("local candidate mismatch")
	}
}
