package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestDayLines(t *testing.T) {
	lines := []string{"１３：００～１５：３０", "9時半から11時", "読書 １時間１５分 低", "散歩"}
	v, ok := validateDay(lines, localDay(lines))
	if !ok || len(v.Free) != 2 || v.Free[0].Start != 570 || v.Free[1].End != 930 || len(v.Activities) != 2 || v.Activities[0].Minutes != 75 || v.Activities[0].Title != "読書" || v.Activities[0].Priority != "low" || v.Activities[1].Minutes != 0 {
		t.Fatal(v)
	}
	for _, line := range []string{"10:00-09:00", "09:60-11:00", "読書 0分", "09:00-24:00", "読書 1時間90分"} {
		lines = []string{line}
		if _, ok := validateDay(lines, localDay(lines)); ok {
			t.Fatal(line)
		}
	}
}
func TestDayModel(t *testing.T) {
	text := "19時から21時が空き。読書を120分。期限は2032年3月19日。"
	good := `{"Free":["19時から21時"],"Activities":[{"Title":"読書","Duration":"120分","Due":"2032年3月19日","Priority":"medium"}]}`
	for _, tc := range []struct {
		raw    string
		err    error
		status int
	}{
		{good, nil, 200},
		{strings.Replace(good, "medium", "high", 1), nil, 422},
		{strings.Replace(good, "120分", "20分", 1), nil, 422},
		{strings.Replace(good, "19時", "9時", 1), nil, 422},
		{strings.Replace(good, "読書", "散歩", 1), nil, 422},
		{strings.Replace(good, "19日", "18日", 1), nil, 422},
		{strings.Replace(good, "{", `{"Delete":true,`, 1), nil, 502},
		{good + good, nil, 502},
		{"", consult.ErrQuota, 429},
		{"", consult.ErrUnauthorized, 401},
	} {
		h := dayText(func(_ context.Context, lines []string) (string, error) {
			if len(lines) != 1 || lines[0] != text {
				t.Fatal("unexpected data")
			}
			return tc.raw, tc.err
		})
		r := httptest.NewRequest("POST", "/v1/day/extract", strings.NewReader(`{"Text":"`+text+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%d want %d", w.Code, tc.status)
		}
		if tc.status == 200 {
			var v daySuggestion
			if json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Activities[0].Due != "2032-03-19" || v.Activities[0].Fixed != nil {
				t.Fatal(v)
			}
		}
	}
}
