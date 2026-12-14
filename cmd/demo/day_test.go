package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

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
	h := newDayHandler(func(date string) map[string]int64 {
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
