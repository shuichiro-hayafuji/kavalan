package weekly

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestWeeklyReadOnly(t *testing.T) {
	b, e := consult.NewBook(consult.Snapshot{Version: "v", Start: "2032-02-09", End: "2032-02-15", Anchor: 15})
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		date    string
		offline bool
		status  int
	}{
		{"2032-02-09", false, 400}, {"invalid", false, 422}, {"2032-02-09", true, 503},
	} {
		h := Handler(b, func() ([]dayplan.RecordedDay, error) {
			if tc.offline {
				return nil, errors.New("offline")
			}
			return nil, nil
		})
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("POST", "/v1/week/review", strings.NewReader(`{"Date":"`+tc.date+`","Reflection":"メモ","OperationID":"one"}`)))
		if w.Code != tc.status {
			t.Fatal(tc, w.Code)
		}
		week, e := b.Week("2032-02-09", "")
		if e != nil || week.Reflection != "" || week.Revision != 0 {
			t.Fatal(week, e)
		}
	}
}
