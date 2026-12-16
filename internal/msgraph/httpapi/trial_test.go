package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

type trialState struct{}

func (trialState) Choices() (dayplan.Choices, error) { return dayplan.Choices{}, nil }

func (trialState) Preferences() (dayplan.Preferences, error) {
	return dayplan.Preferences{Rules: []dayplan.Preference{{Title: "読書", Mode: dayplan.Low, Start: "2032-03-01"}}}, nil
}
func (trialState) History() (dayplan.History, error) { return nil, nil }

func TestDayTrial(t *testing.T) {
	h := Trial(trialState{}, func(date string) map[string]int64 {
		if date != "2032-03-01" {
			t.Fatal(date)
		}
		return map[string]int64{"活動": 5}
	})
	day := dayplan.Day{Date: "2032-03-01", Free: []dayplan.Slot{{Start: 540, End: 660}}, Activities: []dayplan.Activity{
		{Title: " 読書 ", Priority: dayplan.Medium, Minutes: 30},
		{Title: "固定", Priority: dayplan.High, Fixed: &dayplan.Slot{Start: 540, End: 570}},
	}}
	in := map[string]any{"Day": day}
	call := func(status int) TrialResult {
		data, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/v1/day/trial", bytes.NewReader(data))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("got %d want %d", w.Code, status)
		}
		var result TrialResult
		if status == 200 {
			if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"Key", "Digest", "TargetID"} {
				if bytes.Contains(w.Body.Bytes(), []byte(`"`+key+`"`)) {
					t.Fatal(key)
				}
			}
		}
		return result
	}
	first := call(200)
	if first.ExternalCalendarRead || first.Budget != nil || len(first.Applied) != 1 || len(first.Review.Events) != 2 || len(first.Categories) != 1 || first.Categories[0] != "活動" {
		t.Fatal(first)
	}
	var costs []dayplan.Cost
	for _, event := range first.Review.Events {
		amount := int64(0)
		if event.Title == "読書" {
			if event.Priority != dayplan.Low || event.When.Start != 570 {
				t.Fatal(event)
			}
			amount = 7
		} else if event.Title != "固定" || event.When.Start != 540 {
			t.Fatal(event)
		}
		costs = append(costs, dayplan.Cost{ID: event.ID, Category: "活動", Yen: &amount})
	}
	in["Costs"] = costs
	got := call(200)
	if len(got.Budget) != 1 || !got.Budget[0].Exceeds || got.Budget[0].Amounts != nil {
		t.Fatal(got)
	}
	in["Details"] = true
	if got = call(200); got.Budget[0].Amounts.Over != 2 {
		t.Fatal(got)
	}
	costs[0].ID = "unknown"
	call(422)
}
