package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

func TestWeeklyDecision(t *testing.T) {
	h := server()
	in := choiceInput{Input: dayplan.WeekInput{Start: "2032-03-22", Title: "散歩", Minutes: 30, Free: 90, Desired: 2}}
	call := func(path string, status int) choiceView {
		t.Helper()
		b, _ := json.Marshal(in)
		req := httptest.NewRequest("POST", "http://"+addr+"/v1/week/"+path, bytes.NewReader(b))
		req.Header.Set("Origin", "http://"+addr)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d", path, w.Code)
		}
		var v choiceView
		if status == 200 && json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("response")
		}
		return v
	}
	v := call("propose", 200)
	in.Digest = v.Digest
	in.Revision = v.Revision
	in.Action = "edit"
	in.Count = 4
	call("choose", 422)
	in.Count = 1
	in.Input.Free = 60
	call("choose", 409)
	in.Input.Free = 90
	call("choose", 200)
	call("choose", 409)
	history := call("choices", 200)
	if len(history.Past) != 1 || history.Past[0].Count != 1 || history.Rule != nil {
		t.Fatal(history)
	}
	in.Input.Start = "2032-03-29"
	if len(call("choices", 200).Past) != 0 {
		t.Fatal("history scope")
	}
}

type choiceInput = application.ChoiceInput
type choiceView = application.ChoiceView
