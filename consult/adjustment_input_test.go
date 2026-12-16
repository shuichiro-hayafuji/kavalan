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

func adjustmentFixture() Snapshot {
	return Snapshot{Version: "v", Start: "2031-11-15", End: "2032-04-14", Anchor: 15, Schedule: ScheduleData{Rules: []Series{{
		ID: "pass", First: "2031-11-30", Category: "交通費", Every: 1, Card: "A", MonthsLater: 1, PaymentDay: 10, Yen: -200,
		ByMonth: map[time.Month]int64{11: -300}, Exceptions: map[string]Adjustment{"2031-11": {Yen: yen(-250)}, "2032-02": {Skip: true}},
	}}}}
}
func TestAdjustmentInput(t *testing.T) {
	s := adjustmentFixture()
	original := clone(s)
	for _, tt := range []struct {
		text, date string
		amount     int64
	}{
		{"翌月15日", "2032-01-15", -250},
		{"当月25日にして", "2031-12-25", -250},
		{"１，０００円に変更", "2031-12-10", -1000},
		{"2032年2月29日、650円に変更", "2032-02-29", -650},
	} {
		c, e := s.adjustment(adjustmentInput{"v", "pass/2031-11", tt.text})
		if e != nil || c.Question != "" || c.Before.Payment != "2031-12-10" || c.After.Payment != tt.date || c.After.Yen != tt.amount || c.After.Use != "2031-11-30" || !reflect.DeepEqual(original, s) {
			t.Fatal(tt, c, e)
		}
		a, _ := BuildSchedule(s.Start, s.End, s.Schedule.Rules, nil)
		b, _ := BuildSchedule(s.Start, s.End, []Series{*c.Rule}, nil)
		if !reflect.DeepEqual(a.Lines[1:], b.Lines[1:]) || !reflect.DeepEqual(a.Rows[1:], b.Rows[1:]) {
			t.Fatal("unrelated change")
		}
	}
	for _, text := range []string{"翌月32日", "翌月31日、0円", "当月10日", "2032年2月30日", "2031年11月29日", "2032年4月15日", "3月だけ", "-300円", "3 0円", "翌月15日と20日", "100円増額"} {
		c, e := s.adjustment(adjustmentInput{"v", "pass/2031-11", text})
		if e != nil || c.Rule != nil || c.Question == "" {
			t.Fatal(text, c, e)
		}
	}
	if _, e := s.adjustment(adjustmentInput{"old", "pass/2031-11", "翌月15日"}); e != ErrStale {
		t.Fatal(e)
	}
	if _, e := s.adjustment(adjustmentInput{"v", "pass/2032-02", "翌月15日"}); e != ErrSchedule {
		t.Fatal(e)
	}
}
func TestAdjustmentProtected(t *testing.T) {
	for _, modify := range []func(*Snapshot){
		func(s *Snapshot) { s.linked = map[string]string{"series/pass/2031-11": "bank"} },
		func(s *Snapshot) { s.Evidence = map[string]Evidence{"series/pass/2031-11": {Included: true}} },
		func(s *Snapshot) {
			s.Schedule.Bills = []Bill{{Card: "A", Payment: "2031-12-10", Amount: 100, Included: map[string]int64{"pass/2031-11": 100}}}
		},
		func(s *Snapshot) { s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-01-10", Amount: 100}} },
	} {
		s := adjustmentFixture()
		modify(&s)
		if c, e := s.adjustment(adjustmentInput{"v", "pass/2031-11", "翌月15日"}); e != nil || c.Rule != nil || c.Question == "" {
			t.Fatal(c, e)
		}
	}
}
func TestAdjustmentReview(t *testing.T) {
	s := adjustmentFixture()
	s.Schedule = ScheduleData{}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	r := Series{ID: "job", Category: "手当", First: "2031-12-02", Every: 1, Yen: 450, Exceptions: map[string]Adjustment{"2031-12": {Payment: "2031-12-09"}}}
	review, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: []Series{r}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{review.ID, s.Version, "init"}); e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("write")
		}
		return b, nil
	}, nil)
	body, _ := json.Marshal(adjustmentInput{before.Version, "job/2031-12", "620円"})
	req := httptest.NewRequest("POST", "/v1/facts/adjustment-input", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var c adjustmentDraft
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.Rule == nil || c.After.Payment != "2031-12-09" || c.After.Yen != 620 {
		t.Fatal(w.Code, w.Body.String())
	}
	in := ScheduleInput{Version: before.Version, Rules: []Series{*c.Rule}}
	review, e = b.ReviewSchedule(in)
	if e != nil || len(review.Changes) != 1 {
		t.Fatal(e, review.Changes)
	}
	b.Discard(review.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("saved on preview")
	}
	review, e = b.ReviewSchedule(in)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if _, e = b.Import(ConfirmImport{review.ID, before.Version, "adjust"}); e != nil {
			t.Fatal(e)
		}
	}
	after := b.Snapshot()
	if len(after.Facts) != len(before.Facts) || *after.Schedule.Rules[0].Exceptions["2031-12"].Yen != 620 {
		t.Fatal("not applied once")
	}
}

func TestSinglePaymentReview(t *testing.T) {
	s := adjustmentFixture()
	rules := s.Schedule.Rules
	s.Schedule = ScheduleData{}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	initial, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: rules})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{initial.ID, s.Version, "setup"}); e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	single := SinglePayment{Key: "pass/2031-11", Payment: "2032-01-15", Amount: 410}
	for _, bad := range []SinglePayment{
		{"pass/2031-11", "2031-12-10", 250},
		{"pass/2031-11", "2031-11-20", 250},
		{"pass/2031-11", "2032-02-30", 100},
		{"pass/2031-11", "2032-05-10", 100},
		{"pass/2031-11", "2032-01-15", 0},
		{"pass/2031-11", "2032-01-15", -100},
		{"pass/2032-02", "2032-03-12", 120},
	} {
		if r, e := b.ReviewSchedule(ScheduleInput{Version: before.Version, Single: &bad}); e != ErrSchedule || r.ID != "" {
			t.Fatal(bad, e)
		}
	}
	for _, extra := range []ScheduleInput{
		{Rules: rules}, {Bills: []Bill{{Card: "A", Payment: "2032-01-15", Amount: 300}}}, {Assignments: []Assignment{{"a", "b"}}}, {Decisions: []Decision{{Scheduled: "series/pass/2031-12", Choice: "distinct"}}}, {StatementKey: "source"}, {InvoiceSource: &InvoiceSource{}},
	} {
		extra.Version = before.Version
		extra.Single = &single
		if r, e := b.ReviewSchedule(extra); e != ErrSchedule || r.ID != "" {
			t.Fatal(extra, e)
		}
	}
	req := ScheduleInput{Version: before.Version, Single: &single}
	r, e := b.ReviewSchedule(req)
	if e != nil || r.Single == nil || r.Single.Before.Yen != -250 || r.Single.Before.Payment != "2031-12-10" || r.Single.After.Yen != -410 || r.Single.After.Payment != "2032-01-15" || len(r.Changes) != 1 {
		t.Fatal(r.Single, e)
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("preview saved")
	}
	single.Amount = 390
	r, e = b.ReviewSchedule(req)
	if e != nil || r.Single.After.Yen != -390 {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if _, e = b.Import(ConfirmImport{r.ID, before.Version, "change"}); e != nil {
			t.Fatal(e)
		}
	}
	after := b.Snapshot()
	expected := before.Schedule.clone()
	expected.Rules[0].Exceptions["2031-11"] = Adjustment{Yen: yen(-390), Payment: "2032-01-15"}
	if !reflect.DeepEqual(after.Schedule, expected) {
		t.Fatal("rule changed")
	}
	if _, e = b.ReviewSchedule(req); e != ErrStale {
		t.Fatal(e)
	}
	// 金額が通常額と同じなら、入出金日のみ例外として残す。
	dateOnly := SinglePayment{"pass/2031-12", "2032-02-16", 200}
	r, e = b.ReviewSchedule(ScheduleInput{Version: after.Version, Single: &dateOnly})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, after.Version, "date"}); e != nil {
		t.Fatal(e)
	}
	if b.Snapshot().Schedule.Rules[0].Exceptions["2031-12"].Yen != nil {
		t.Fatal("unexpected amount override")
	}
}
