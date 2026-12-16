package consult

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestServiceEndInput(t *testing.T) {
	rule := Series{ID: "media", Category: "Studio ３６５", First: "2032-01-31", Every: 1, Card: "見本カード", MonthsLater: 1, PaymentDay: 12, Yen: -900, ByMonth: map[time.Month]int64{2: -700}, Exceptions: map[string]Adjustment{"2032-02": {Payment: "2032-04-05"}}}
	b, e := NewBook(Snapshot{Version: "v", Anchor: 15, Start: "2032-02-15", End: "2032-07-14", Opening: 5000})
	if e != nil {
		t.Fatal(e)
	}
	r, e := b.ReviewSchedule(ScheduleInput{Version: "v", Rules: []Series{rule}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "seed"}); e != nil {
		t.Fatal(e)
	}
	s := b.Snapshot()
	for _, text := range []string{"Studio ３６５は２０３２年２月２９日が最終利用日です。", "Studio ３６５の最終利用日は2032-02-29", "Studio ３６５を今月末で解約済み", "Studio ３６５は今月末で利用終了"} {
		q := recurringInput{s.Version, text}
		d, e := s.recurring(q)
		if e != nil || d.ExistingID != "media" || d.Last != "2032-02-29" || d.First != rule.First || d.ByMonth[2] != -700 || d.Card != rule.Card || d.PaymentDay != 12 {
			t.Fatal(text, d, e)
		}
		ai, e := s.quotedRecurring(q, `{"Last":"2032-05-31","ExistingID":"fake"}`)
		if e != nil || !reflect.DeepEqual(ai, d) {
			t.Fatal(ai, e)
		}
	}
	if _, e := s.recurring(recurringInput{"old", "Studio ３６５は今月末で利用終了"}); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	rule.Last = "2032-02-29"
	in := ScheduleInput{Version: s.Version, Rules: []Series{rule}}
	r, e = b.ReviewSchedule(in)
	if e != nil || r.ID == "" || len(r.Schedule.Lines) != 1 || r.Schedule.Lines[0].Use != "2032-02-29" || r.Schedule.Lines[0].Payment != "2032-04-05" || r.Schedule.Lines[0].Yen != -700 {
		t.Fatal(e, r.Schedule.Lines)
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("破棄後に保存値が変わりました")
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "discarded"}); e == nil {
		t.Fatal("破棄済み")
	}
	r, e = b.ReviewSchedule(in)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, "end"}); e != nil {
			t.Fatal(e)
		}
	}
	after := b.Snapshot()
	if !reflect.DeepEqual(after.Schedule.Rules, []Series{rule}) || len(after.Facts) != 1 || after.Facts[0].Date != "2032-04-05" {
		t.Fatal(after.Schedule, after.Facts)
	}
}

func TestServiceEndChecks(t *testing.T) {
	s := stopSample(t)
	for _, line := range []string{"動画を解約済み", "動画は2031年12月31日に解約済み", "動画は今月末で解約したら？", "動画は12月31日が最終利用日", "動画は2032年2月30日が最終利用日", "動画は2031年12月30日が最終利用日", "動画は2032年4月15日が最終利用日", "画は今月末で利用終了", "動画は今月末で利用終了かも", "動画は今月末で利用終了、別の支出も解約"} {
		d, e := s.quotedRecurring(recurringInput{s.Version, line}, `{}`)
		if e != nil || d.Question == "" || d.ExistingID != "" || d.Last != "" {
			t.Fatal(line, d, e)
		}
	}
	for _, change := range []func(*Snapshot){
		func(x *Snapshot) { x.Schedule.Rules[0].Last = "2032-03-31" },
		func(x *Snapshot) { x.Schedule.Rules[0].Yen = 12 },
		func(x *Snapshot) { x.Schedule.Rules = append(x.Schedule.Rules, x.Schedule.Rules[0]) },
		func(x *Snapshot) { x.Schedule.Rules[0].Exceptions = map[string]Adjustment{"2032-02": {Skip: true}} },
		func(x *Snapshot) {
			x.Schedule.Bills = []Bill{{Card: "c", Payment: "2032-02-12", Amount: 12, Included: map[string]int64{"private/2032-01": 12}}}
		},
		func(x *Snapshot) { x.linked = map[string]string{"series/private/2032-01": "bank"} },
		func(x *Snapshot) { x.Facts[1].Confidence = "confirmed" },
	} {
		x := clone(s)
		change(&x)
		d, e := x.recurring(recurringInput{x.Version, "動画は今月末で利用終了"})
		if e != nil || d.Question == "" || d.ExistingID != "" {
			t.Fatal(d, e)
		}
	}
}
