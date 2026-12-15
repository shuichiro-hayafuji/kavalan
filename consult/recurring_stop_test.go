package consult

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func stopSample(t *testing.T, bills ...Bill) Snapshot {
	t.Helper()
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-04-14", Opening: 16, Anchor: 15, Schedule: ScheduleData{Rules: []Series{
		{ID: "private", Category: "動画", First: "2031-12-31", Every: 1, Yen: -12, Card: "c", PaymentDay: 12, MonthsLater: 1},
	}, Bills: bills}}
	p, e := s.scheduleFor(s.Schedule)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range p.Rows {
		s.Facts = append(s.Facts, row.Fact)
	}
	return s
}
func TestStopConversation(t *testing.T) {
	s := stopSample(t)
	old := clone(s)
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, `{"Query":{"Kind":"recurring_period","Start":"2032-01-15","End":"2032-01-15","Category":"動画"}}`, `{"Answer":"確認済み"}`))
	if e != nil || !slices.Contains(r.SpendingChoices, stopQuestion) {
		t.Fatal(e, r)
	}
	for i, want := range [][]string{{"2031-12-31まで", "2032-02-12の引き落とし", "期末残高-32円", "初回は2032-02-12までに8円", "期末残高4円、必要な補填額0円"}, {"2032-02-14まで", "2032-03-12の引き落とし", "期末残高-8円、必要な補填額8円"}} {
		r, e = th.Discuss(t.Context(), s, uint64(i+1), []string{stopQuestion, "この期間でやめたら？"}[i], nil)
		if e != nil || !r.LocalPreview || len(r.Proposals) > 0 || len(r.Sources) != 1 || len(r.BudgetChecks) == 0 {
			t.Fatal(e, r)
		}
		for _, v := range want {
			if !strings.Contains(r.Text, v) {
				t.Fatal(v, r.Text)
			}
		}
	}
	if !reflect.DeepEqual(old, s) || strings.Contains(th.previous[len(th.previous)-1], "動画") {
		t.Fatal("保存または履歴への混入")
	}
}
func TestStopProtectsBills(t *testing.T) {
	c := recurringContext{spans: []Query{{Category: "動画"}}}
	for _, tc := range []struct {
		included map[string]int64
		want     string
	}{
		{map[string]int64{"private/2032-01": 5}, "2032-02-12の引き落とし"},
		{map[string]int64{"private/2032-01": 12}, "2032-03-12の引き落とし"},
		{nil, "2032-03-12の引き落とし"},
	} {
		s := stopSample(t, Bill{Card: "c", Payment: "2032-02-12", Amount: 15, Confirmed: true, Included: tc.included})
		r, _, e := c.follow(s, stopQuestion)
		if e != nil || !strings.Contains(r.Text, tc.want) || !strings.Contains(r.Text, "終了　期末残高-11円") {
			t.Fatal(e, r.Text)
		}
	}
	s := stopSample(t)
	s.linked = map[string]string{"series/private/2032-01": "bank"}
	s.Facts[2].Confidence = "confirmed"
	s.Facts[3].Confidence = "unknown"
	r, _, e := c.follow(s, stopQuestion)
	if e != nil || !strings.Contains(r.Text, "見つかりません") {
		t.Fatal(e, r.Text)
	}
	s.Schedule.Rules = append(s.Schedule.Rules, Series{ID: "other", Category: "動画", First: s.Start, Every: 1, Yen: -6})
	r, _, e = c.follow(s, stopQuestion)
	if e != nil || !strings.Contains(r.Text, "特定できません") {
		t.Fatal(e, r.Text)
	}
}

func TestStopScope(t *testing.T) {
	s := stopSample(t)
	q := Query{Kind: "recurring_stop", Category: "動画", Start: "2031-12-31", End: s.End}
	for _, bad := range []Query{
		{Kind: q.Kind, Start: q.Start, End: s.End},
		{Kind: q.Kind, Category: q.Category, Start: s.End, End: s.End},
		{Kind: q.Kind, Category: q.Category, Start: q.Start, End: "2032-01-31"},
		{Kind: q.Kind, Category: q.Category, Start: "2031-12-32", End: s.End},
	} {
		if _, err := s.Select(bad); err == nil {
			t.Fatal(bad)
		}
	}
	s.ForecastStart = "2032-01-01"
	s.AsOf = "2032-01-01T00:00:00+09:00"
	s.BalanceSource = "private"
	if _, err := s.Select(q); err == nil {
		t.Fatal("過去の終了日")
	}
	q.Start = s.since()
	r, err := s.Select(q)
	if err != nil || r.Start != s.since() || r.Stop == nil || r.Stop.After == nil || r.Stop.After.Closing != 4 {
		t.Fatal(err, r)
	}
	q.Category = "未登録"
	r, err = s.Select(q)
	if err != nil || r.Stop.Missing == "" || r.Stop.Before != nil || r.Stop.After != nil {
		t.Fatal(err, r)
	}
}

func TestNamedStop(t *testing.T) {
	s := stopSample(t)
	name := "Studio ３６５"
	s.Schedule.Rules[0].Category = name
	for i := range s.Facts {
		s.Facts[i].Category = name
	}
	before := clone(s)
	question := name + "を今月末で解約したらいくら浮く？"
	r, e := s.Discuss(t.Context(), question, nil)
	if e != nil || !r.LocalPreview || len(r.Sources) != 1 || len(r.BudgetChecks) == 0 || len(r.Proposals) != 0 {
		t.Fatal(r, e)
	}
	for _, v := range []string{"2032-01-12の12円", "2032-02-12の引き落とし", "必要な補填額32円", "必要な補填額0円", "期末残高は36円増え、必要な補填額は32円減ります", "契約や予定は変更していません"} {
		if !strings.Contains(r.Text, v) {
			t.Fatal(v, r.Text)
		}
	}
	var th Thread
	first, e := th.Discuss(t.Context(), s, 0, question, nil)
	if e != nil || first.Text != r.Text || !slices.Contains(first.SpendingChoices, "その次の月は？") {
		t.Fatal(e, first)
	}
	next, e := th.Discuss(t.Context(), s, 1, "その次の月は？", nil)
	if e != nil || !strings.Contains(next.Text, name+"の継続支出を確認しました。2032-01-15〜2032-02-14") {
		t.Fatal(e, next)
	}
	if strings.Contains(strings.Join(th.previous, ""), name) || !reflect.DeepEqual(s, before) {
		t.Fatal("相談履歴または保存値を確認")
	}
	for _, bad := range []string{"Studio", "Studio 365", "Studio ３６５と別件"} {
		r, e := s.Discuss(t.Context(), bad+"を今月末でやめたら？", nil)
		if e != nil || !strings.Contains(r.Text, "特定できません") || r.stopCompared {
			t.Fatal(e, r)
		}
	}
	for _, q := range []string{"Studio ３６５を今月末で解約して", "Studio ３６５を今月末で解約したら来月はいくら？", "このサービスを今月でやめたら？"} {
		if _, ok, _ := s.namedStop(q); ok {
			t.Fatal(q)
		}
	}
}

func TestStopRetained(t *testing.T) {
	for _, tc := range []struct {
		billDate, wantDate string
		amount, want       int64
	}{
		{"2032-01-12", "2032-01-12", 5, 12},
		{"2032-01-10", "2032-01-10", 5, 5},
		{"2032-01-14", "2032-01-12", 5, 7},
		{"2032-01-14", "2032-01-14", 12, 12},
	} {
		s := stopSample(t, Bill{Card: "c", Payment: tc.billDate, Amount: 23, Confirmed: true, Included: map[string]int64{"private/2031-12": tc.amount}})
		q := Query{Kind: "recurring_stop", Category: "動画", Start: "2031-12-31", End: s.End}
		a, e := s.Select(q)
		if e != nil || a.Stop.FirstRetained != tc.wantDate || a.Stop.RetainedYen != tc.want || a.Stop.FirstSaving != "2032-02-12" {
			t.Fatal(tc, e, a.Stop)
		}
		s.linked = map[string]string{"bill/c/2032-01": "bank"}
		s.linked["series/private/2031-12"] = "bank-2"
		a, e = s.Select(q)
		if e != nil || a.Stop.FirstRetained != "" || a.Stop.RetainedYen != 0 {
			t.Fatal(tc, e, a.Stop)
		}
	}
	s := stopSample(t, Bill{Card: "c", Payment: "2032-01-12", Amount: 23})
	a, e := s.Select(Query{Kind: "recurring_stop", Category: "動画", Start: "2031-12-31", End: s.End})
	if e != nil || a.Stop.FirstRetained != "" {
		t.Fatal(e, a.Stop)
	}
}

func TestNamedStopEarlyGap(t *testing.T) {
	s := stopSample(t)
	expense := int64(-50)
	income := int64(100)
	s.Facts = append(s.Facts, Fact{ID: "early", Date: "2032-01-13", Yen: &expense, Category: "用具", Confidence: "confirmed"}, Fact{ID: "later", Date: "2032-01-15", Yen: &income, Category: "入金", Confidence: "estimated"})
	r, e := s.Discuss(t.Context(), "動画を今月末で解約したら？", nil)
	if e != nil || !strings.Contains(r.Text, "期末残高は36円増えます。必要な補填額は変わりません。") || strings.Count(r.Text, "初回は2032-01-13までに46円") != 2 {
		t.Fatal(r.Text, e)
	}
}
