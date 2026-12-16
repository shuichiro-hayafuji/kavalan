package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestStopToInput(t *testing.T) {
	s := stopIncomeSample(t)
	plan, e := s.scheduleFor(s.Schedule)
	if e != nil {
		t.Fatal(e)
	}
	s.Evidence = map[string]Evidence{}
	for _, row := range plan.Rows {
		s.Evidence[row.Fact.ID] = row.Evidence
	}
	before := clone(s)
	var th Thread
	for i, q := range []string{"動画とAudio 2を今月末で解約したら？", stopExclude} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, nil)
		if e != nil || len(r.ServiceEnds) != 2 || len(r.Proposals) != 0 {
			t.Fatal(e, r.Text, r.ServiceEnds)
		}
		d := r.ServiceEnds[0]
		if d.Version != s.Version || d.Category != "動画" || d.RuleID != "private" || d.Last != "2031-12-31" || d.Question != "" {
			t.Fatal(d)
		}
		if d := r.ServiceEnds[1]; d.Question == "" || d.RuleID != "" {
			t.Fatal(d)
		}
	}
	if !reflect.DeepEqual(s, before) || strings.Contains(strings.Join(th.previous, ""), "private") {
		t.Fatal(th.previous)
	}
	r, e := th.Discuss(t.Context(), s, 2, "動画を今月末で解約したら？", nil)
	if e != nil || len(r.ServiceEnds) != 1 {
		t.Fatal(e, r.Text)
	}
	d := r.ServiceEnds[0]
	rule := s.Schedule.Rules[0]
	rule.Last = d.Last
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := b.ReviewSchedule(ScheduleInput{Version: d.Version, Rules: []Series{rule}})
	if e != nil || preview.ID == "" || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal(e)
	}
	b.Discard(preview.ID)
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("破棄後の変更")
	}
	if _, e = b.ReviewSchedule(ScheduleInput{Version: "old", Rules: []Series{rule}}); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestStopToInputChecks(t *testing.T) {
	s := stopSample(t)
	r, e := s.Discuss(t.Context(), "動画を今月末で解約したら？", nil)
	if e != nil || len(r.ServiceEnds) != 1 || r.ServiceEnds[0].RuleID == "" {
		t.Fatal(e, r.Text, r.ServiceEnds)
	}
	duplicate := s.Schedule.Rules[0]
	duplicate.ID = "other"
	s.Schedule.Rules = append(s.Schedule.Rules, duplicate)
	if d := s.endCandidate("動画", s.Schedule.Rules[0].First); d.ExistingID != "" || !strings.Contains(d.Question, "複数") {
		t.Fatal(d)
	}
	s = stopSample(t)
	s.Facts[1].Confidence = "confirmed"
	if d := s.endCandidate("動画", s.Schedule.Rules[0].First); d.ExistingID != "" || d.Question == "" {
		t.Fatal(d)
	}
}

func TestStopToInputGroupChoice(t *testing.T) {
	s := togetherSample(t)
	s.Schedule.Rules[1].First = "2031-12-25"
	s.Facts = nil
	plan, e := s.scheduleFor(s.Schedule)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range plan.Rows {
		s.Facts = append(s.Facts, row.Fact)
	}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "動画とAudio 2を今月末で解約したら？", nil)
	if e != nil || len(r.ServiceEnds) != 2 || r.ServiceEnds[0].RuleID != "private" || r.ServiceEnds[1].RuleID != "audio" {
		t.Fatal(e, r.ServiceEnds)
	}
	if strings.Contains(th.previous[0], "audio") || strings.Contains(th.previous[0], "private") {
		t.Fatal(th.previous)
	}
	r, e = th.Discuss(t.Context(), s, 1, "動画を今月末で解約したら？", nil)
	if e != nil || len(r.ServiceEnds) != 1 || r.ServiceEnds[0].RuleID != "private" {
		t.Fatal(e, r.ServiceEnds)
	}
}
