package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func TestDraftBudgetRequiresCurrentPreferences(t *testing.T) {
	for _, mode := range []string{"before", "during"} {
		t.Run(mode, func(t *testing.T) {
			q, c, targets := msgraph.NewDemo()
			const date = "2032-03-10"
			day := dayplan.Day{Date: date, Free: []dayplan.Slot{{Start: 540, End: 660}}, Activities: []dayplan.Activity{
				{Title: "読書", Priority: dayplan.Medium, Minutes: 30},
			}}
			pause := func() {
				if _, e := q.SavePreferences(dayplan.Preferences{Rules: []dayplan.Preference{{Title: "読書", Mode: dayplan.Pause, Start: date, End: date}}}); e != nil {
					t.Fatal(e)
				}
			}
			reads := 0
			h := Handler(func(string) map[string]int64 {
				reads++
				if mode == "during" && reads == 1 {
					pause()
				}
				return map[string]int64{"活動": 1}
			}, q, c, targets, false)
			call := func(path string, in DayInput, status int) []byte {
				t.Helper()
				data, e := json.Marshal(in)
				if e != nil {
					t.Fatal(e)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/day/"+path, bytes.NewReader(data)))
				if w.Code != status || status != 200 && w.Body.Len() != 0 {
					t.Fatal(path, w.Code, status)
				}
				return w.Body.Bytes()
			}
			var draft struct {
				Key     string
				Preview msgraph.Preview
			}
			if err := json.Unmarshal(call("preview", DayInput{Day: day}, 200), &draft); err != nil {
				t.Fatal(err)
			}
			amount := int64(2)
			in := DayInput{Key: draft.Key, Digest: draft.Preview.Digest, Costs: []dayplan.Cost{{ID: draft.Preview.Review.Events[0].ID, Category: "活動", Yen: &amount}}}
			if mode == "before" {
				pause()
			}
			for _, path := range []string{"compare", "categories", "preview", "confirm"} {
				call(path, in, 409)
			}
			if mode == "before" && reads != 0 || mode == "during" && reads != 1 {
				t.Fatal("stale request", reads)
			}
			call("preview", DayInput{Day: day}, 412)
			day.Date = "2032-03-11"
			call("preview", DayInput{Day: day}, 200)
			if days, e := q.Days(); e != nil || len(days) != 0 {
				t.Fatal("unexpected registration")
			}
		})
	}
}
