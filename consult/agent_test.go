package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAgentReadScope(t *testing.T) {
	b, err := NewBook(fixture())
	if err != nil {
		t.Fatal(err)
	}
	const date = "2032-02-13"
	if _, err = b.SaveDay(DayChange{Date: date, OperationID: "private-operation", Grams: 54000}); err != nil {
		t.Fatal(err)
	}
	if _, err = b.SaveDay(DayChange{Date: "2032-02-14", Revision: 1, OperationID: "other", Grams: 55555}); err != nil {
		t.Fatal(err)
	}
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	plans := func(d string) (ScheduleSummary, error) {
		reads++
		if d != date {
			t.Fatal(d)
		}
		return ScheduleSummary{Plans: 1, Placed: 2, Unplaced: 3}, nil
	}
	question := "日別確認 2032-02-13の食事、体重、予定"
	next := func(ctx context.Context, tur Turn) (string, error) {
		ReportChatRoute(ctx, "demo")
		raw, _ := json.Marshal(tur)
		if strings.Contains(string(raw), "private-operation") || strings.Contains(string(raw), "55.555") {
			t.Fatal("unrelated data")
		}
		if tur.Question != question {
			if len(tur.DaySkills) != 0 || strings.Contains(string(raw), "54.000") || strings.Contains(string(raw), "private-answer") {
				t.Fatal("history")
			}
			if tur.Question == "別テーマ" && len(tur.Previous) != 0 {
				t.Fatal("topic")
			}
			return `{"Answer":"ok"}`, nil
		}
		if len(tur.DaySkills) != 3 {
			t.Fatal(tur.DaySkills)
		}
		switch n := len(tur.History); n {
		case 0:
			return `{"Query":{"Kind":"budgets","Category":"social","Start":"2032-02-13","End":"2032-02-14"}}`, nil
		case 1, 2, 3:
			op, _ := json.Marshal(map[string]any{"DayRead": tur.DaySkills[n-1]})
			return string(op), nil
		case 4:
			if !strings.Contains(tur.History[2].Result, "54.000") || !strings.Contains(tur.History[3].Result, "活動は2件") {
				t.Fatal(tur.History)
			}
			return `{"Answer":"private-answer"}`, nil
		}
		t.Fatal("too many calls")
		return "", nil
	}
	h := AppWithSchedule(func(*http.Request, bool) (*Book, error) { return b, nil }, next, plans)
	for i, text := range []string{question, "続き", "別の相談：別テーマ"} {
		data, _ := json.Marshal(map[string]any{"Question": text, "ThreadID": id, "Revision": i})
		w := request(h, "consult/chat", string(data))
		var reply Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || i == 0 && len(reply.Sources) != 4 {
			t.Fatal(i, w.Code, w.Body.String())
		}
	}
	if reads != 1 {
		t.Fatal(reads)
	}
}

func TestAgentRejectsActions(t *testing.T) {
	b, err := NewBook(fixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{`{"Register":{}}`, `{"DayRead":{"Kind":"予定","Date":"2032-02-13"}}`, `{"DayRead":{"Kind":"体重","Date":"2032-02-14"}}`, `{"DayRead":{"Kind":"体重","Date":"2032-02-13","Photo":true}}`, `{"DayRead":{"Kind":"体重","Date":"2032-02-13"}}`} {
		a := agent{book: b, model: func(context.Context, Turn) (string, error) { return op, nil }}
		if _, err := b.Snapshot().answer(t.Context(), "日別確認 2032-02-13の体重", a); err != ErrStep {
			t.Fatal(op, err)
		}
	}
}

func TestAgentRefresh(t *testing.T) {
	b, err := NewBook(fixture())
	if err != nil {
		t.Fatal(err)
	}
	const date = "2032-02-13"
	const query = "2032-02-13の体重は？"
	save := func(n, grams int) {
		_, err := b.SaveDay(DayChange{Date: date, OriginalDate: map[int]string{1: date}[n], OperationID: string(rune('a' + n)), Grams: grams, Revision: n})
		if err != nil {
			t.Fatal(err)
		}
	}
	save(0, 54000)
	changed := false
	a := agent{book: b, model: func(ctx context.Context, tur Turn) (string, error) {
		if len(tur.History) == 0 {
			return `{"DayRead":{"Kind":"体重","Date":"2032-02-13"}}`, nil
		}
		if !changed {
			save(1, 54100)
			changed = true
		} else if !strings.Contains(tur.History[0].Result, "54.100") {
			t.Fatal("old result")
		}
		return `{"Answer":"確認"}`, nil
	}}
	if _, err := b.Snapshot().answer(t.Context(), query, a); err != ErrStale {
		t.Fatal("changed", err)
	}
	if _, err := b.Snapshot().answer(t.Context(), query, a); err != nil {
		t.Fatal(err)
	}
}

func TestDailyAnswerUsesOnlyReadRecords(t *testing.T) {
	for _, reads := range []int{0, 1, 2} {
		b, err := NewBook(fixture())
		if err != nil {
			t.Fatal(err)
		}
		const date = "2032-02-13"
		if _, err = b.SaveDay(DayChange{Date: date, OperationID: "weight", Grams: 54000}); err != nil {
			t.Fatal(err)
		}
		id, err := b.StartThread()
		if err != nil {
			t.Fatal(err)
		}
		const question = date + "の食事と体重"
		next := func(ctx context.Context, turn Turn) (string, error) {
			ReportChatRoute(ctx, "demo")
			if turn.Question != question {
				raw, _ := json.Marshal(turn.Previous)
				if strings.Contains(string(raw), date) || strings.Contains(string(raw), "99 kg") || strings.Contains(string(raw), "54.000") {
					t.Errorf("%d件照会後の履歴に日別情報が残った", reads)
				}
				return `{"Answer":"ok"}`, nil
			}
			if len(turn.History) < reads {
				kind := []string{"体重", "食事"}[len(turn.History)]
				return `{"DayRead":{"Kind":"` + kind + `","Date":"2032-02-13"}}`, nil
			}
			return `{"Answer":"99 kg、食事は999 kcal、残高は確定です。"}`, nil
		}
		h := AppWithSchedule(func(*http.Request, bool) (*Book, error) { return b, nil }, next, func(string) (ScheduleSummary, error) { return ScheduleSummary{}, nil })
		for i, q := range []string{question, "家計の相談"} {
			data, _ := json.Marshal(map[string]any{"Question": q, "ThreadID": id, "Revision": i})
			w := request(h, "consult/chat", string(data))
			var r Reply
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil {
				t.Fatal(w.Code)
			}
			if i == 0 && (len(r.Sources) != reads || strings.Contains(r.Text, "99") || strings.Contains(r.Text, "残高") ||
				strings.Contains(r.Text, "54.000 kg") != (reads > 0) || strings.Contains(r.Text, "食事の記録") != (reads == 2) ||
				strings.Contains(r.Text, "未照会") != (reads < 2)) {
				t.Errorf("%d件照会時の回答 %q", reads, r.Text)
			}
		}
	}
}
