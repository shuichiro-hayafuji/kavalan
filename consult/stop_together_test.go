package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func togetherSample(t *testing.T) Snapshot {
	t.Helper()
	s := stopSample(t)
	s.Opening = 40
	s.Schedule.Rules = append(s.Schedule.Rules, Series{ID: "audio", Category: "Audio 2", First: "2032-01-15", Every: 1, Yen: -6})
	plan, e := s.scheduleFor(s.Schedule)
	if e != nil {
		t.Fatal(e)
	}
	s.Facts = nil
	for _, row := range plan.Rows {
		s.Facts = append(s.Facts, row.Fact)
	}
	return s
}

func TestCombinedStop(t *testing.T) {
	s := togetherSample(t)
	before := clone(s)
	// 単独の補填額の改善は26円と18円。同時にやめると26円で不足が解消する。
	for _, tc := range []struct {
		names            []string
		closing, funding int64
	}{
		{[]string{"動画"}, 10, 0},
		{[]string{"Audio 2"}, -8, 8},
		{[]string{"動画", "Audio 2"}, 28, 0},
	} {
		a, e := s.stopCategories(tc.names, "2031-12-31", s.End)
		if e != nil || a.Stop.Before.Funding != 26 || a.Stop.After.Funding != tc.funding || a.Stop.After.Closing != tc.closing {
			t.Fatal(tc, a.Stop, e)
		}
	}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "動画とAudio 2を今月末でまとめて解約したら？", nil)
	if e != nil || !r.LocalPreview || len(r.Sources) != 1 || !r.stopCompared || len(r.BudgetChecks) == 0 || len(r.Proposals) != 0 || !slices.Contains(r.SpendingChoices, "動画を今月末で解約したら？") {
		t.Fatal(e, r)
	}
	for _, v := range []string{"2032-01-12の12円", "期末残高は54円増え、必要な補填額は26円減ります", "動画　2032-02-12から支出減", "Audio 2　2032-01-15から支出減"} {
		if !strings.Contains(r.Text, v) {
			t.Fatal(v, r.Text)
		}
	}
	one, e := th.Discuss(t.Context(), s, 1, "動画を今月末で解約したら？", nil)
	if e != nil || !strings.Contains(one.Text, "期末残高は36円増え") || strings.Contains(one.Text, "Audio") {
		t.Fatal(e, one)
	}
	if !reflect.DeepEqual(s, before) || strings.Contains(strings.Join(th.previous, ""), "動画") || strings.Contains(strings.Join(th.previous, ""), "Audio") {
		t.Fatal("履歴または保存値")
	}
}

func TestCombinedStopScope(t *testing.T) {
	s := togetherSample(t)
	for _, text := range []string{"動画、動画", "動画、未登録", "動画とAudio", "動画、", "動画、A、B、C、D、E、F"} {
		var th Thread
		r, e := th.Discuss(t.Context(), s, 0, text+"を今月でやめたら？", nil)
		if e != nil || r.Text == "" || r.stopCompared || len(r.SpendingChoices) > 0 || strings.Contains(th.previous[0], "動画") {
			t.Fatal(text, e, r)
		}
	}
	s.Schedule.Rules = append(s.Schedule.Rules, Series{ID: "ambiguous", Category: "動画とAudio 2", Every: 1, First: s.Start, Yen: -1})
	r, e := s.Discuss(t.Context(), "動画とAudio 2を今月でやめたら", nil)
	if e != nil || r.stopCompared || !strings.Contains(r.Text, "区切り") {
		t.Fatal(e, r)
	}
	r, e = s.Discuss(t.Context(), "動画、Audio 2を今月でやめたら", nil)
	if e != nil || !r.stopCompared {
		t.Fatal(e, r)
	}
}

func TestCombinedStopStep(t *testing.T) {
	s := togetherSample(t)
	const req = `{"StopTogether":{"Start":"2031-12-31","End":"2032-04-14","Categories":["動画","Audio 2"]}}`
	const q = "動画とAudio 2の両方を年内でやめる場合の見通しは？"
	r, e := s.Discuss(t.Context(), q, func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return req, nil
		}
		x := turn.History[0]
		var a Selection
		if json.Unmarshal([]byte(x.Result), &a) != nil || a.Stop.After.Closing != 28 || x.BudgetGapCounts == nil || strings.Contains(x.Result, "動画") || strings.Contains(x.Result, "Audio") || !slices.Equal(a.Stop.FirstByCategory, []string{"2032-02-12", "2032-01-15"}) {
			t.Fatal(x)
		}
		return `{"Answer":"試算しました"}`, nil
	})
	if e != nil || !r.stopCompared || len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Detail, "補填額は26円減ります") {
		t.Fatal(e, r)
	}
	for _, bad := range []string{strings.Replace(req, "Audio 2", "無関係", 1), strings.Replace(req, "動画", "Audio", 1), strings.Replace(req, "2031-12-31", "2031-12-32", 1), strings.Replace(req, "2032-04-14", "2032-04-10", 1), strings.Replace(req, `,"Audio 2"`, "", 1), strings.Replace(req, "{", `{"Answer":"保存",`, 1), strings.Replace(req, "Start", "Save", 1)} {
		if _, e := s.Discuss(t.Context(), q, cardSteps(t, bad)); e != ErrStep {
			t.Fatal(bad, e)
		}
	}
}

func TestCombinedStopSharedBill(t *testing.T) {
	s := togetherSample(t)
	audio := &s.Schedule.Rules[1]
	audio.Card = "c"
	audio.First = "2031-12-22"
	audio.MonthsLater = 1
	audio.PaymentDay = 12
	s.Schedule.Bills = []Bill{
		{Card: "c", Payment: "2032-01-12", Confirmed: true, Amount: 30, Included: map[string]int64{"private/2031-12": 12, "audio/2031-12": 3}},
		{Card: "c", Payment: "2032-02-12", Confirmed: true, Amount: 35, Included: map[string]int64{"private/2032-01": 12, "audio/2032-01": 2}},
	}
	p, e := s.scheduleFor(s.Schedule)
	if e != nil {
		t.Fatal(e)
	}
	s.Facts = nil
	for _, row := range p.Rows {
		s.Facts = append(s.Facts, row.Fact)
	}
	a, e := s.stopCategories([]string{"動画", "Audio 2"}, "2031-12-31", s.End)
	if e != nil || a.Stop.RetainedYen != 18 || a.Stop.FirstRetained != "2032-01-12" || a.Stop.FirstSaving != "2032-02-12" || !slices.Equal(a.Stop.FirstByCategory, []string{"2032-03-12", "2032-02-12"}) || a.Stop.After.Closing != 40-30-3-35 {
		t.Fatal(e, a.Stop)
	}
}
