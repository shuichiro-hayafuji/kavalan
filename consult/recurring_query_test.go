package consult

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRecurringPeriods(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-06-14", Anchor: 15,
		Schedule: ScheduleData{Rules: []Series{
			{ID: "private-id", Category: "private-service", First: "2032-03-16", Every: 1, Card: "private-card", Yen: -10, PaymentDay: 20, Exceptions: map[string]Adjustment{"2032-03": {Payment: "2032-04-18"}}},
			{ID: "end", Category: "end", First: "2032-03-20", Last: "2032-03-20", Every: 1, Yen: -8},
			{ID: "increase", Category: "loan", First: "2032-03-15", Every: 1, Yen: -3, ByMonth: map[time.Month]int64{4: -7}},
			{ID: "start", Category: "new", First: "2032-05-14", Every: 1, Yen: -2},
			{ID: "salary", Category: "pay", First: "2032-03-20", Every: 1, Yen: 999},
		}}}
	q := Query{"recurring_change", "2032-05-14", "2032-05-14", ""}
	r, err := s.Select(q)
	if err != nil {
		t.Fatal(err)
	}
	c := r.Recurring
	if r.Start != "2032-03-15" || r.End != "2032-05-14" || c.Current.Start != "2032-04-15" || c.Current.Used != 19 || c.Current.Due != 29 || c.Current.Earlier != 10 || c.Current.Estimated != 29 || c.UsedDelta != -2 || c.DueDelta != 18 || len(c.Changes) != 4 {
		t.Fatal(c)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "private") || !strings.Contains(selectionSource(q, r).Detail, "private-service") {
		t.Fatal(string(raw))
	}
	for _, reason := range []string{"利用開始", "利用終了", "利用額が変化", "決済日が通常の期間から移動"} {
		if !strings.Contains(c.Description(), reason) {
			t.Fatal(c.Description())
		}
	}
	q.Category = "loan"
	only, e := s.Select(q)
	if e != nil || only.Recurring.UsedDelta != 4 || len(only.Recurring.Changes) != 1 {
		t.Fatal(only, e)
	}
	q.End = "2032-05-15"
	if _, e := s.Select(q); e == nil {
		t.Fatal("range")
	}
	q.Start = "2032-03-15"
	q.End = q.Start
	first, e := s.Select(q)
	if e != nil || first.Recurring.Previous != nil || first.Recurring.Missing == "" {
		t.Fatal(first, e)
	}
}

func TestRecurringPortions(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-06-14", Anchor: 15,
		Schedule: ScheduleData{Rules: []Series{{ID: "x", Category: "media", Card: "A", First: "2032-03-21", Every: 1, MonthsLater: 1, PaymentDay: 20, Yen: -20}},
			Bills: []Bill{{Card: "A", Payment: "2032-04-19", Amount: 999, Confirmed: true, Included: map[string]int64{"x/2032-03": 12}},
				{Card: "A", Payment: "2032-05-19", Amount: 100, Included: map[string]int64{"x/2032-03": 3}}}}}
	r, e := s.Select(Query{"recurring_change", "2032-05-15", "2032-05-15", "media"})
	if e != nil {
		t.Fatal(e)
	}
	c := r.Recurring
	if c.Current.Used != 20 || c.Current.Due != 3 || c.Current.Pending != 20 || c.Current.Estimated != 3 || c.Previous.Pending != 0 || c.Previous.Due != 17 || c.Previous.Estimated != 5 || c.PendingDelta != 20 {
		t.Fatal(c, c.Previous)
	}
}
