package consult

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestSeasonalInput(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14", Anchor: 15}
	parse := func(text string) recurringDraft {
		q := recurringInput{s.Version, text}
		d, e := s.recurring(q)
		if e != nil {
			t.Fatal(text, e)
		}
		ai, e := s.quotedRecurring(q, `{"Category":"別件","Normal":"300円","Months":["5月"]}`)
		if e != nil || !reflect.DeepEqual(ai, d) {
			t.Fatal(text, d, ai, e)
		}
		return d
	}
	base := "会費は毎月22日に310円を支払い、"
	for _, v := range []string{"7月から半年ごとに総額700円", "毎年１月から６か月ごとに３９０円追加。", "1月を起点に半年に一度700円に増額", "7月から半年に一回390円増額"} {
		d := parse(base + v)
		if d.Question != "" || d.Yen != -310 || d.First != "2032-03-22" || !reflect.DeepEqual(d.ByMonth, map[time.Month]int64{1: -700, 7: -700}) {
			t.Fatal(v, d)
		}
	}
	d := parse("手当は毎月5日100円入金。12月から半年ごとに追加で40円")
	if d.Yen != 100 || d.First != "2032-04-05" || d.ByMonth[12] != 140 || d.ByMonth[6] != 140 {
		t.Fatal(d)
	}
	for _, bad := range []string{"0月から半年ごとに総額500円", "13月から半年ごとに総額500円", "半年ごとに総額700円追加", "半年ごとに999999999円追加", "半年ごとに総額50円", "半年ごとに総額700円かも", "半年ごとに総額1 000円", "半年ごとに総額700円、別件は200円", "2033年7月から半年ごとに総額500円"} {
		d := parse(base + bad)
		if d.Question == "" || d.Yen != 0 || len(d.Options) > 0 {
			t.Fatal(bad, d)
		}
	}
	if _, e := s.recurring(recurringInput{"old", base + "半年ごとに追加で80円"}); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestSeasonalOptions(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14", Anchor: 15, Opening: 2600}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	parse := func(text string) recurringDraft {
		d, e := s.recurring(recurringInput{s.Version, text})
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	q := parse("Studio 365は毎月22日に310円を支払い、半年ごとに700円")
	if q.Yen != 0 || q.Question == "" || len(q.Options) != 6 {
		t.Fatal(q)
	}
	for i, o := range q.Options {
		r := parse(o.Text)
		if r.Yen != 0 || r.Question == "" || len(r.Options) != 2 {
			t.Fatal(r)
		}
		for j, choice := range r.Options {
			d := parse(choice.Text)
			amount := []int64{-700, -1010}[j]
			m := time.Month(i + 1)
			if d.Category != "Studio 365" || d.Yen != -310 || !reflect.DeepEqual(d.ByMonth, map[time.Month]int64{m: amount, m + 6: amount}) {
				t.Fatal(d)
			}
			rule := Series{ID: "fee", Category: d.Category, First: d.First, Yen: d.Yen, Every: d.Every, ByMonth: d.ByMonth}
			rev, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: []Series{rule}})
			if e != nil || len(rev.Schedule.Lines) != 6 || rev.After.Forecast.Days[len(rev.After.Forecast.Days)-1].Closing != 2600-5*310+amount {
				t.Fatal(rev.Schedule, e)
			}
			b.Discard(rev.ID)
		}
	}
	if !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("候補確認中の保存")
	}
}
