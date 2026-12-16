package consult

import (
	"testing"
	"time"
)

func TestPayWindow(t *testing.T) {
	s := Snapshot{Start: "2032-01-01", End: "2032-09-14", Version: "v1"}
	for _, tt := range []struct{ text, first, last string }{
		{"給与は2032年4月15日から毎月額面10万円、手取り82000円入金", "2032-04-15", ""},
		{"給与は2032-01-31から2032年2月29日まで毎月手取り８２０００円", "2032-01-31", "2032-02-29"},
		{"給与は2032年4月15日から2032年6月15日まで毎月手取り82000円", "2032-04-15", "2032-06-15"},
	} {
		q := recurringInput{s.Version, tt.text}
		d, e := s.quotedRecurring(q, "{}")
		if e != nil || d.Question != "" || d.First != tt.first || d.Last != tt.last || d.Yen != 82000 || d.Every != 1 || d.Category != "給与" || d.ExistingID != "" {
			t.Fatal(tt, d, e)
		}
	}
	for _, line := range []string{
		"給与は2032年4月15日から2032年3月15日まで毎月手取り82000円",
		"給与は2032年4月15日から2032年6月16日まで毎月手取り82000円",
		"給与は2032年2月30日から毎月手取り82000円",
		"給与は2032年10月15日から毎月手取り82000円",
		"給与は2032年4月15日から毎月額面10万円",
		"給与は2032年4月15日から毎月手取り82000円、賞与も入金",
		"勤務期間は2032年4月15日から毎月手取り82000円",
		"給与は2032年4月15日が最終入金日",
	} {
		if d, e := s.quotedRecurring(recurringInput{s.Version, line}, "{}"); e != nil || d.Question == "" || d.First != "" {
			t.Fatal(line, d, e)
		}
	}
}
func TestFinalPay(t *testing.T) {
	r := Series{ID: "old", Category: "給与", First: "2032-04-15", Every: 1, Yen: 81000, ByMonth: map[time.Month]int64{5: 80000}}
	s := Snapshot{Version: "v1", Start: "2032-03-15", End: "2032-09-14", Schedule: ScheduleData{Rules: []Series{r}}}
	q := recurringInput{s.Version, "給与は2032年6月15日が最終入金日"}
	d, e := s.quotedRecurring(q, "{}")
	if e != nil || d.Last != "2032-06-15" || d.ExistingID != "old" || d.ByMonth[5] != 80000 || s.Schedule.Rules[0].Last != "" {
		t.Fatal(d, e)
	}
	for _, change := range []func(*Series){
		func(x *Series) { x.Exceptions = map[string]Adjustment{"2032-07": {Skip: true}} },
		func(x *Series) { x.Exceptions = map[string]Adjustment{"2032-06": {Skip: true}} },
		func(x *Series) { x.Exceptions = map[string]Adjustment{"2032-05": {Payment: "2032-06-20"}} },
		func(x *Series) { x.First = "2032-04-16" },
		func(x *Series) { x.Last = "2032-08-15" },
		func(x *Series) { x.Yen = -400 },
		func(x *Series) { x.Every = 2 },
		func(x *Series) { s.Schedule.Rules = append(s.Schedule.Rules, r) },
	} {
		s.Schedule.Rules = []Series{r}
		change(&s.Schedule.Rules[0])
		if d, e := s.recurring(q); e != nil || d.Question == "" || d.ExistingID != "" {
			t.Fatal(d, e)
		}
	}
}
