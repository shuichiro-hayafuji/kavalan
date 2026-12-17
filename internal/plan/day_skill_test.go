package plan

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
)

func TestDayReadContract(t *testing.T) {
	const date = "2032-02-13"
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "session-private", model: "test", expires: time.Now().Add(time.Hour)}
	s := consult.Snapshot{Version: "v", Start: "2032-02-01", End: "2032-02-29", Anchor: 15, Opening: 932164}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = book.SaveDay(consult.DayChange{OperationID: "private-weight", Date: date, Grams: 51025}); err != nil {
		t.Fatal(err)
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Store        *bool
			Input        []struct{ Content string }
		}
		if r.URL.String() != resource+"/responses" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Input) != 1 || body.Store == nil || *body.Store {
			t.Fatal("transport")
		}
		raw := body.Input[0].Content
		var turn consult.Turn
		if json.Unmarshal([]byte(raw), &turn) != nil {
			t.Fatal("turn")
		}
		for _, s := range []string{"932164", "private-weight", "session-private"} {
			if strings.Contains(raw, s) {
				t.Fatal("unrelated records")
			}
		}
		if calls == 1 {
			return response(200, delta(`{"Answer":"prior-answer"}`)+done)
		}
		if calls == 6 {
			if strings.Contains(body.Instructions, "DayRead") || len(turn.DaySkills) != 0 || len(turn.Previous) != 0 || strings.Contains(raw, "51.025") || strings.Contains(raw, "day-answer") {
				t.Fatal("scope")
			}
			return response(200, delta(`{"Answer":"new"}`)+done)
		}
		if len(turn.Previous) != 0 || strings.Contains(raw, "prior-answer") || !strings.Contains(body.Instructions, "DaySkills") || !strings.Contains(body.Instructions, `"DayRead"`) || len(turn.DaySkills) != 3 || len(turn.History) != calls-2 {
			t.Fatal("day instructions", calls)
		}
		if calls <= 4 {
			op, _ := json.Marshal(map[string]any{"DayRead": turn.DaySkills[calls-2]})
			return response(200, delta(string(op))+done)
		}
		if !strings.Contains(raw, "51.025") || !strings.Contains(raw, "計画1件") || !strings.Contains(raw, "食事の記録") {
			t.Fatal("missing results")
		}
		return response(200, delta(`{"Answer":"day-answer"}`)+done)
	})
	plans := func(d string) (consult.ScheduleSummary, error) {
		if d != date {
			t.Fatal("wrong date")
		}
		return consult.ScheduleSummary{Plans: 1}, nil
	}
	h := c.Wrap(consult.AppWithSchedule(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, c.Next, plans))
	for i, q := range []string{"今月の予算について", date + "の食事・体重・予定を教えて", "別の相談：予算について"} {
		data, _ := json.Marshal(map[string]any{"ThreadID": id, "Revision": i, "Question": q})
		w := visit(h, "/v1/consult/chat", "local", string(data))
		if w.Code != 200 || calls != []int{1, 5, 6}[i] {
			t.Fatal(w.Code, calls)
		}
	}
}

func TestDayReadStops(t *testing.T) {
	for _, tc := range []struct {
		action       string
		status, want int
	}{
		{`{"DayRead":{"Kind":"予定","Date":"2032-02-13"}}`, 200, 502},
		{`{"DayRead":{"Kind":"体重","Date":"2032-02-14"}}`, 200, 502},
		{`{"DayRead":{"Kind":"体重","Date":"2032-02-13","Photo":true}}`, 200, 502},
		{`{"Register":{}}`, 200, 502},
		{"", 401, 401}, {"", 403, 401}, {"", 429, 429},
	} {
		c := fresh(t)
		c.Welcomed = true
		c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
		book, err := consult.NewBook(consult.Snapshot{Version: "v", Start: "2032-02-01", End: "2032-02-29", Anchor: 15})
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		c.http.Transport = transport(func(r *http.Request) *http.Response {
			calls++
			if r.URL.String() != resource+"/responses" || calls > 1 {
				t.Fatal("unexpected request")
			}
			return response(tc.status, delta(tc.action)+done)
		})
		h := c.Wrap(consult.AppWithSchedule(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, c.Next, func(string) (consult.ScheduleSummary, error) {
			t.Fatal("unauthorized schedule read")
			return consult.ScheduleSummary{}, nil
		}))
		w := visit(h, "/v1/consult/chat", "local", `{"Question":"2032-02-13の体重を教えて"}`)
		if calls != 1 || w.Code != tc.want || w.Body.Len() != 0 || book.Snapshot().Version != "v" {
			t.Fatal(tc, w.Code, calls)
		}
	}
}

func TestRejectMixedInstructionsBeforeTransport(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		return response(200, delta(`{"Answer":"unexpected"}`)+done)
	})
	ctx := context.WithValue(t.Context(), browserKey{}, "local")
	const q = "2032-02-13の体重"
	week, _, ok := application.WeekSkill("2032-02-13の週の振り返り")
	if !ok {
		t.Fatal("week")
	}
	day := consult.Exchange{Request: `{"DayRead":{"Kind":"体重","Date":"2032-02-13"}}`, Result: `"private"`}
	for _, turn := range []consult.Turn{
		{Question: q},
		{Question: "予算", History: []consult.Exchange{day}},
		{Question: q, DaySkills: application.DaySkills(q), StopAvailable: true},
		{Question: q, DaySkills: application.DaySkills(q), ExpenseAvailable: true},
		{Question: "2032-02-13の週の振り返り", DaySkills: []application.Skill{week}, History: []consult.Exchange{day}},
		{Question: q, DaySkills: application.DaySkills("2032-02-14の体重")},
		{Question: q, DaySkills: application.DaySkills("2032-02-13の体重と食事")},
		{Question: q, DaySkills: application.DaySkills(q), Previous: []string{"private"}},
		{Question: q, DaySkills: application.DaySkills(q), History: []consult.Exchange{{Request: `{"Query":{"Kind":"budgets"}}`, Result: "private"}}},
		{Question: "予算", DaySkills: application.DaySkills(q)},
	} {
		if _, err := c.Next(ctx, turn); err != consult.ErrStep || calls != 0 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	}
}
