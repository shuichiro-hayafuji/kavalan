package consult

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestRecurringInput(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-05-14", Anchor: 15}
	for _, tt := range []struct {
		line, first     string
		normal, special int64
	}{
		{"教材費は毎月20日に2,400円を支払い、4月と8月は6,000円", "2031-12-20", -2400, -6000},
		{"教材費は毎月２０日　２，４００円の引き落とし。毎年４月・８月は６０００円増額。", "2031-12-20", -2400, -8400},
		{"手当は毎月5日に100円入金、4月、8月は53円追加", "2032-01-05", 100, 153},
		{"日用品は毎月15日230円払う", "2031-12-15", -230, 0},
	} {
		c, e := s.recurring(recurringInput{s.Version, tt.line})
		if e != nil || c.Question != "" || c.First != tt.first || c.Yen != tt.normal || c.ByMonth[4] != tt.special || c.ByMonth[8] != tt.special {
			t.Fatal(c, e)
		}
	}
	for _, line := range []string{"教材費は毎月5日100円", "教材費は毎月0日100円支払い", "教材費は毎月5日100円支払い、0月は4円", "教材費は毎月5日100円支払い、4月と4月は4円", "教材費は毎月5日100円支払い、4月は4円か5円", "手当は毎月3日1 0円入金", "手当は毎月3日999,999,999円入金、8月は1円増額", "手当は毎月3日10円入金、8月は1円、12月は2円", "4月から手当は毎月3日10円入金", "手当は毎月3日10円入金かも"} {
		c, e := s.recurring(recurringInput{s.Version, line})
		if e != nil || c.Question == "" || c.Category != "" || c.Yen != 0 {
			t.Fatal(line, c, e)
		}
	}
	s.Start = "2032-02-01"
	for _, day := range []string{"29", "31"} {
		c, e := s.recurring(recurringInput{"v", "教材費は毎月" + day + "日100円払う"})
		if e != nil || (c.Question == "") != (day == "29") {
			t.Fatal(day, c, e)
		}
	}
}
func TestRecurringInputReview(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-05-14", Anchor: 15}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("write access")
		}
		return b, nil
	}, nil)
	call := func(version string, want int) recurringDraft {
		body, _ := json.Marshal(recurringInput{version, "教材費は毎月20日に2,400円を支払い、4月と8月は6,000円"})
		r := httptest.NewRequest("POST", "/v1/facts/recurring-input", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var c recurringDraft
		if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &c) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return c
	}
	c := call("v", 200)
	rule := Series{ID: "trial", Category: c.Category, First: c.First, Every: 1, Yen: c.Yen, ByMonth: c.ByMonth}
	in := ScheduleInput{Version: s.Version, Rules: []Series{rule}}
	review, e := b.ReviewSchedule(in)
	if e != nil || len(review.Schedule.Lines) != 5 || review.Schedule.Lines[4].Yen != -6000 {
		t.Fatal(e, review.Schedule.Lines)
	}
	b.Discard(review.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("saved without confirmation")
	}
	rule.ByMonth[time.April] = -5500
	review, e = b.ReviewSchedule(in)
	if e != nil || review.Schedule.Lines[4].Yen != -5500 {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if _, e := b.Import(ConfirmImport{review.ID, review.Version, "trial"}); e != nil {
			t.Fatal(e)
		}
	}
	if len(b.Snapshot().Facts) != 5 {
		t.Fatal("duplicated")
	}
	call("v", 409)
}
