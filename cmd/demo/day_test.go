package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
)

type dayInput = httpapi.DayInput
type taskInput = httpapi.TaskInput

func TestPlanDayDemo(t *testing.T) {
	h := server()
	send := func(path string, in any, code int, out any) {
		t.Helper()
		b, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "http://"+addr+"/v1/day/"+path, bytes.NewReader(b))
		req.Header.Set("Origin", "http://"+addr)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s: %d want %d", path, rec.Code, code)
		}
		if out != nil && json.Unmarshal(rec.Body.Bytes(), out) != nil {
			t.Fatal("response")
		}
	}
	day := dayplan.Day{Date: "2032-03-15", Free: []dayplan.Slot{{Start: 540, End: 660}}, Activities: []dayplan.Activity{
		{Title: "読書", Minutes: 30, Priority: dayplan.Medium},
		{Title: "打合せ", Priority: dayplan.High, Fixed: &dayplan.Slot{Start: 570, End: 600}},
	}}
	var draft struct {
		Key     string
		Preview msgraph.Preview
	}
	send("preview", dayInput{Day: day}, 200, &draft)
	before := draft.Preview
	id := before.Review.Events[0].ID
	fixed := before.Review.Events[1].ID
	edits := []dayplan.Placement{{ID: fixed, Slot: dayplan.Slot{Start: 540, End: 570}}}
	send("preview", dayInput{Key: draft.Key, Edits: &edits}, 422, nil)
	edits = []dayplan.Placement{}
	send("preview", dayInput{Key: draft.Key, Edits: &edits, Keep: map[string]bool{id: true}}, 200, &draft)
	send("confirm", dayInput{Key: draft.Key, Digest: before.Digest}, 409, nil)
	var days map[string]msgraph.DayStatus
	send("history", dayInput{}, 200, &days)
	if len(days) != 0 {
		t.Fatal("changes before approval")
	}
	for i := 0; i < 2; i++ {
		send("confirm", dayInput{Key: draft.Key, Digest: draft.Preview.Digest}, 200, &days)
		d := days[draft.Key]
		if len(days) != 1 || len(d.Events.Writes) != 1 || d.Events.Writes[0].Outcome != msgraph.Confirmed || d.Tasks == nil || d.Tasks.Writes[0].Outcome != msgraph.Confirmed {
			t.Fatal("registration")
		}
	}
	send("missed", dayInput{Key: draft.Key, ID: id, Missed: true}, 422, nil)
	send("missed", dayInput{Key: draft.Key, ID: fixed, Missed: true}, 200, &days)
	if len(days[draft.Key].Missed) != 1 {
		t.Fatal("missing report")
	}
	send("preview", map[string]any{"Sources": "other"}, 400, nil)
	day.Activities[0].Title = "打合せ"
	send("preview", dayInput{Day: day}, 422, nil)
}

func TestDayOptIn(t *testing.T) {
	reads := 0
	h := testDayHandler(func(date string) map[string]int64 {
		reads++
		if date != "2032-03-15" {
			t.Fatal(date)
		}
		return map[string]int64{"demo": 12345}
	})
	call := func(route string, in dayInput, status int) string {
		t.Helper()
		b, _ := json.Marshal(in)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/day/"+route, bytes.NewReader(b)))
		if w.Code != status {
			t.Fatal(route, w.Code)
		}
		return w.Body.String()
	}
	var d struct {
		Key     string
		Preview msgraph.Preview
	}
	raw := call("preview", dayInput{Day: dayplan.Day{Date: "2032-03-15", Free: []dayplan.Slot{{Start: 540, End: 600}}, Activities: []dayplan.Activity{{Title: "fixture", Priority: dayplan.Low}}}}, 200)
	if json.Unmarshal([]byte(raw), &d) != nil {
		t.Fatal("preview")
	}
	in := dayInput{Key: d.Key, Digest: d.Preview.Digest}
	call("history", dayInput{}, 200)
	call("compare", dayInput{Key: d.Key, Digest: "old"}, 409)
	if reads != 0 {
		t.Fatal("implicit read")
	}
	if s := call("categories", in, 200); s != "[\"demo\"]\n" {
		t.Fatal(s)
	}
	n := int64(13579)
	in.Costs = []dayplan.Cost{{ID: d.Preview.Review.Events[0].ID, Category: "demo", Yen: &n}}
	if s := call("compare", in, 200); bytes.Contains([]byte(s), []byte("Amounts")) || !bytes.Contains([]byte(s), []byte(`"Exceeds":true`)) {
		t.Fatal(s)
	}
	in.Details = true
	if s := call("compare", in, 200); !bytes.Contains([]byte(s), []byte(`"Over":1234`)) {
		t.Fatal(s)
	}
	call("confirm", in, 200)
	if reads != 3 {
		t.Fatal("unexpected read")
	}
}

func TestTaskToSchedule(t *testing.T) {
	h := testDayHandler(nil)
	call := func(path string, in dayInput, status int, out any) {
		t.Helper()
		b, _ := json.Marshal(in)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/day/"+path, bytes.NewReader(b)))
		if w.Code != status {
			t.Fatalf("%s: %d want %d", path, w.Code, status)
		}
		if out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatal("response")
		}
	}
	task := dayInput{Key: "task-demo-0000001", Task: &taskInput{Title: "fixture"}}
	var options []msgraph.DemoTask
	call("task", task, 200, &options)
	call("task", task, 200, &options)
	if len(options) != 1 || options[0].Due != "" {
		t.Fatal(options)
	}
	first := options[0]
	task.Task.Due = "2032-03-20"
	call("task", task, 409, nil)
	task.Key = "task-demo-0000002"
	call("task", task, 200, &options)
	if len(options) != 2 || options[0].Due+options[1].Due != "2032-03-20" {
		t.Fatal(options)
	}
	var days map[string]msgraph.DayStatus
	call("history", dayInput{}, 200, &days)
	if len(days) != 0 {
		t.Fatal("deadline created event")
	}
	var draft struct {
		Key     string
		Preview msgraph.Preview
	}
	in := dayInput{Day: dayplan.Day{Date: "2032-03-15", Free: []dayplan.Slot{{Start: 540, End: 660}}, Activities: []dayplan.Activity{
		{Title: "fixture", Priority: dayplan.Low, Minutes: 30},
		{Title: "meeting", Priority: dayplan.High, Fixed: &dayplan.Slot{Start: 570, End: 600}},
	}}, Links: map[string]string{"fixture": "invalid"}}
	call("preview", in, 409, nil)
	in.Links["fixture"] = first.ID
	call("preview", in, 200, &draft)
	if len(draft.Preview.Review.Events) != 2 || len(draft.Preview.Review.Delete) != 0 {
		t.Fatal("schedule")
	}
	call("confirm", dayInput{Key: draft.Key, Digest: draft.Preview.Digest}, 200, &days)
	call("task-options", dayInput{}, 200, &options)
	if len(options) != 2 {
		t.Fatal("automatic removal")
	}
	in.Day.Date = "2032-03-16"
	call("preview", in, 200, &draft)
	// もう一方の画面では、同じ元タスクを予定に入れた案を開いたままにする。
	stale := draft
	call("preview", in, 200, &stale)
	placements := []dayplan.Placement{}
	call("preview", dayInput{Key: draft.Key, Edits: &placements}, 200, &draft)
	if len(draft.Preview.Review.Delete) != 1 || draft.Preview.Review.Delete[0].TaskID != first.ID {
		t.Fatal("wrong deletion")
	}
	confirm := dayInput{Key: draft.Key, Digest: draft.Preview.Digest}
	call("confirm", confirm, 409, nil)
	call("task-options", dayInput{}, 200, &options)
	if len(options) != 2 {
		t.Fatal("premature removal")
	}
	confirm.DeleteIDs = []string{first.ID}
	call("confirm", confirm, 200, &days)
	call("confirm", confirm, 200, &days)
	call("task-options", dayInput{}, 200, &options)
	if len(options) != 1 || options[0].ID == first.ID || days[draft.Key].Events.Deletes[0] != msgraph.Confirmed {
		t.Fatal("cleanup")
	}
	call("confirm", dayInput{Key: stale.Key, Digest: stale.Preview.Digest}, 409, nil)
	call("history", dayInput{}, 200, &days)
	if _, ok := days[stale.Key]; ok {
		t.Fatal("削除済みのタスクが新しい予定として確定されました")
	}
	call("preview", in, 409, nil)
}

func testDayHandler(f func(string) map[string]int64) http.Handler {
	q, c, t := msgraph.NewDemo()
	return newDayHandler(f, q, c, t)
}

func TestDayEntryAlongsidePlanning(t *testing.T) {
	h := server()
	const path = "http://" + addr + "/v1/day"
	entry := []byte(`{"OperationID":"example","Date":"2034-12-31","Grams":60000,"Revision":0}`)
	for _, origin := range []string{"", "http://" + addr, "http://" + addr} {
		r := httptest.NewRequest("POST", path, bytes.NewReader(entry))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if origin == "" {
			if w.Code != 403 {
				t.Fatal(w.Code)
			}
			continue
		}
		if w.Code != 200 || w.Header().Get("Location") != "" {
			t.Fatal("day entry", w.Code, w.Header().Get("Location"))
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", path+"?date=2034-12-31", nil))
	var day struct{ Revision, Grams int }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &day) != nil || day.Revision != 1 || day.Grams != 60000 {
		t.Fatal(w.Code, day)
	}
}
