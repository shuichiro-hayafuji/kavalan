package consult

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const cycleExample = "見本定期券は2032年3月31日から3か月ごとに5,678円を見本カードで購入、翌月10日に引落"

func TestCycleDraftReview(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14", Anchor: 15}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	for _, line := range []string{cycleExample, "２０３２年３月３１日から３ヶ月ごとに見本定期券を見本カードで５，６７８円で購入。引落日は翌月１０日です。"} {
		c, e := s.recurring(recurringInput{"v", line})
		if e != nil || c.Question != "" || c.First != "2032-03-31" || c.Every != 3 || c.Yen != -5678 || c.PaymentDay != 10 || c.MonthsLater != 1 || c.Card != "見本カード" || c.Category != "見本定期券" {
			t.Fatal(line, c, e)
		}
		rule := Series{ID: "trial", Category: c.Category, First: c.First, Every: c.Every, Yen: c.Yen, Card: c.Card, MonthsLater: c.MonthsLater, PaymentDay: c.PaymentDay}
		in := ScheduleInput{Version: s.Version, Rules: []Series{rule}}
		review, e := b.ReviewSchedule(in)
		if e != nil || len(review.Schedule.Lines) != 2 || len(review.Schedule.Rows) != 2 {
			t.Fatal(e, review.Schedule)
		}
		for i, want := range [][2]string{{"2032-03-31", "2032-04-10"}, {"2032-06-30", "2032-07-10"}} {
			l := review.Schedule.Lines[i]
			f := review.Schedule.Rows[i].Fact
			if l.Use != want[0] || l.Payment != want[1] || f.Date != want[1] || f.Yen == nil || *f.Yen != -5678 || f.Confidence != "estimated" {
				t.Fatal(l, f)
			}
		}
		b.Discard(review.ID)
		if !reflect.DeepEqual(before, b.Snapshot()) {
			t.Fatal("saved")
		}
	}
	if _, e := s.recurring(recurringInput{"old", cycleExample}); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestCycleDates(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-05-14", Anchor: 15}
	for _, tc := range []struct {
		first string
		want  string
	}{{"2031-11-30", "2031-12-31"}, {"2032-01-31", "2032-02-29"}, {"2032-05-12", "2032-06-30"}} {
		c, e := s.recurring(recurringInput{"v", "教材費は" + tc.first + "から毎月100円を見本カードで支払い、翌月31日引き落とし"})
		if e != nil || c.Every != 1 || c.First != tc.first {
			t.Fatal(c, e)
		}
		a, e := BuildSchedule(s.Start, s.End, []Series{{ID: "sample", Category: c.Category, First: c.First, Every: c.Every, Yen: c.Yen, Card: c.Card, MonthsLater: c.MonthsLater, PaymentDay: c.PaymentDay}}, nil)
		if e != nil || len(a.Lines) == 0 || a.Lines[0].Payment != tc.want {
			t.Fatal(a, e)
		}
	}
}

func TestCardCycleReject(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14", Anchor: 15}
	for _, pair := range [][2]string{{"3月31日", "2月31日"}, {"3月31日", "1月31日"}, {"3月31日", "12月31日"}, {"翌月10日", "翌月32日"}, {"3か月", "0か月"}, {"3か月", "121か月"}, {"5,678", "0"}, {"5,678", "5 678"}, {"見本カード", "カード"}, {"見本カード", "現金"}, {"見本カード", "見本 カード"}, {"見本カード", "未定"}, {"購入", "購入しない"}, {"翌月10日に引落", "翌月引落"}, {"翌月10日に引落", "翌月10日に引落、別の支払いも追加"}} {
		c, e := s.recurring(recurringInput{"v", strings.Replace(cycleExample, pair[0], pair[1], 1)})
		if e != nil || c.Question == "" || c.Category != "" || c.Yen != 0 {
			t.Fatal(pair, c, e)
		}
	}
}

func TestCycleQuotes(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14", Anchor: 15}
	x := cycleQuotes{"見本定期券", "2032年3月31日", "3か月ごと", "5,678円", "見本カード", "翌月10日"}
	raw, _ := json.Marshal(x)
	for _, pair := range [][2]string{{"", ""}, {"5,678", "678"}, {"見本カード", "カード"}, {"3か月", "2か月"}, {"10日", "11日"}, {"31日", "30日"}, {"見本定期券", "定期券"}, {"}", `,"Save":true}`}} {
		c, e := s.quotedRecurring(recurringInput{"v", cycleExample}, strings.Replace(string(raw), pair[0], pair[1], 1))
		if e != nil || (c.Question == "") != (pair[0] == "") {
			t.Fatal(pair, c, e)
		}
	}
}

func TestCycleReconcileBill(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15}
	c, e := s.recurring(recurringInput{"v", cycleExample})
	if e != nil || c.Question != "" {
		t.Fatal(e, c)
	}
	rule := Series{ID: "pass", Category: c.Category, First: c.First, Every: c.Every, Yen: c.Yen, Card: c.Card, MonthsLater: c.MonthsLater, PaymentDay: c.PaymentDay}
	for _, tc := range []struct {
		covered int64
		held    bool
		total   int64
	}{{5678, false, 7000}, {3000, false, 9678}, {0, false, 12678}, {0, true, 7000}} {
		bill := Bill{Card: "見本カード", Payment: "2032-04-10", Amount: 7000, Confirmed: true}
		if !tc.held {
			bill.Included = map[string]int64{"pass/2032-03": tc.covered}
		}
		plan, err := BuildSchedule(s.Start, s.End, []Series{rule}, []Bill{bill})
		if err != nil || len(plan.Lines) != 1 || plan.Lines[0].Review != tc.held {
			t.Fatal(err, plan)
		}
		var total int64
		for _, row := range plan.Rows {
			if row.Fact.Date != "2032-04-10" {
				t.Fatal(row)
			}
			if row.Fact.Confidence != "unknown" {
				total -= *row.Fact.Yen
			}
		}
		if total != tc.total {
			t.Fatal(tc, total)
		}
	}
}

func TestCycleServiceName(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-09-14", Anchor: 15}
	x := cycleQuotes{"Studio　３６５+", "2032年3月31日", "毎月", "900円", "見本カード", "翌月10日"}
	raw, _ := json.Marshal(x)
	for _, line := range []string{"Studio　３６５+は2032年3月31日から毎月900円を見本カードで購入、翌月10日", "2032年3月31日から毎月にStudio　３６５+を見本カードで900円支払い、翌月10日"} {
		q := recurringInput{"v", line}
		d, e := s.recurring(q)
		if e != nil || d.Category != x.Category || d.Yen != -900 || d.Card != x.Card || d.Every != 1 || d.MonthsLater != 1 || d.PaymentDay != 10 {
			t.Fatal(line, d, e)
		}
		got, e := s.quotedRecurring(q, string(raw))
		if e != nil || !reflect.DeepEqual(d, got) {
			t.Fatal(got, e)
		}
		for _, name := range []string{"Studio", "Studio　365+", "３６５+"} {
			got, e = s.quotedRecurring(q, strings.Replace(string(raw), x.Category, name, 1))
			if e != nil || got.Question == "" {
				t.Fatal(got, e)
			}
		}
		for _, pair := range [][2]string{{"900円", "9 00円"}, {"翌月10日", "翌月1 0日"}, {"Studio", "解約Studio"}, {"見本カード", "見本 カード"}} {
			got, e = s.recurring(recurringInput{"v", strings.Replace(line, pair[0], pair[1], 1)})
			if e != nil || got.Question == "" {
				t.Fatal(got, e)
			}
		}
	}
}
