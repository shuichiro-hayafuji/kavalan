package consult

import (
	"math"
	"reflect"
	"testing"
)

func TestAwaitingExpenses(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts,
		Fact{"later", "後", s.End, yen(-25), "unknown"},
		Fact{"before", "先", s.Start, yen(-50), "unknown"},
		Fact{"same", "同日", s.Start, yen(20), "estimated"},
		Fact{"income", "未確認入金", s.Start, yen(100), "unknown"},
		Fact{"undated", "未定", "", yen(-150), "unknown"},
		Fact{"past", "期間外", "2032-02-12", yen(-180), "unknown"})
	original := clone(s)
	o, e := s.Cashflow()
	if e != nil || o.AwaitingUnavailable || o.AwaitingExpenses == nil {
		t.Fatal(e, o.AwaitingUnavailable)
	}
	a := o.AwaitingExpenses
	if a.Amount != 75 || a.Count != 2 || a.Items[0].Category != "先" || a.Required.First != s.End || a.Required.Total != 15 || a.Required.FirstDebit == nil || a.Required.FirstDebit.Without != 10 || a.Planned.First != "2032-02-14" || a.Planned.Total != 70 || a.Planned.CurrentTotal != 0 || o.PlannedFunding.Total != 0 || o.WithoutIncome.Planned.Total != 15 || !reflect.DeepEqual(s, original) {
		t.Fatal(a, o.WithoutIncome)
	}
	for _, i := range []int{3, 4} {
		s.Facts[i].Confidence = "estimated"
	}
	explicit, e := s.Cashflow()
	if e != nil || explicit.AwaitingExpenses != nil || !reflect.DeepEqual(explicit.PlannedFunding.Deadlines, a.Planned.Deadlines) || !reflect.DeepEqual(explicit.RequiredFunding.Periods, a.Required.Periods) {
		t.Fatal(e, explicit.PlannedFunding)
	}
	s.Facts[3].Confidence = "unknown"
	s.Facts[3].Yen = yen(math.MinInt64)
	safe, e := s.Cashflow()
	if e != nil || safe.AwaitingExpenses != nil || !safe.AwaitingUnavailable || safe.Required.Days[3].Closing != 10 {
		t.Fatal(e, safe.AwaitingUnavailable)
	}
}

func TestExpenseEvidence(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{"expense", "確認待ち", s.End, yen(-90), "unknown"}, Fact{"income", "入金", s.End, yen(120), "unknown"})
	q := FundingRequest{Version: s.Version, IncludeAwaitingExpenses: true}
	f, e := s.Funding(q)
	if e != nil || f.PendingCount != 1 || f.PendingAmount != 90 || f.Current.Total != 15 || f.Proposed.Total != 105 {
		t.Fatal(e, f.PendingCount, f.Proposed.Total)
	}
	req := EvidenceRequest{Version: s.Version, IncludeAwaitingExpenses: true, Query: Query{Kind: "room_unknown"}}
	rows, e := s.evidenceRows(req)
	if e != nil || len(rows) != 4 {
		t.Fatal(e, rows)
	}
	for _, r := range rows {
		if r.TrialDebit != (r.Category == "確認待ち") {
			t.Fatal(r)
		}
	}
	req.SeparatePendingCards = true
	q.SeparatePendingCards = true
	if _, e = s.evidenceRows(req); e != ErrCandidate {
		t.Fatal(e)
	}
	if _, e = s.Funding(q); e != ErrChange {
		t.Fatal(e)
	}
	q.SeparatePendingCards = false
	q.PendingScope = &CardMonth{"demo", "2032-02"}
	if _, e = s.Funding(q); e != ErrChange {
		t.Fatal(e)
	}
	req.SeparatePendingCards = false
	req.Version = "old"
	if _, e = s.evidenceRows(req); e != ErrStale {
		t.Fatal(e)
	}
}

func TestExpenseFundingTiming(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts, Fact{"early", "前日", "2032-02-14", yen(-4), "unknown"}, Fact{"due", "当日", "2032-02-15", yen(-8), "unknown"})
	before := clone(s)
	for _, tc := range []struct {
		date          string
		before, after int64
	}{
		{"2032-02-14", 10, 8},
		{"2032-02-15", 14, 4},
		{"2032-03-16", 21, 0},
	} {
		r, e := s.Funding(FundingRequest{Version: s.Version, IncludeAwaitingExpenses: true, AvailableFrom: tc.date, TrialNet: yen(3)})
		if e != nil || !r.IncludeAwaitingExpenses || r.PendingCount != 2 || r.PendingAmount != 12 || r.Proposed.BeforeAvailable != tc.before || r.Proposed.Total-tc.before != tc.after || r.Current.Total != 10 || r.TrialNet == nil {
			t.Fatal(tc, e, r)
		}
	}
	q := FundingRequest{Version: s.Version, IncludeAwaitingExpenses: true, AvailableFrom: "2032-02-15", TrialNet: yen(6)}
	held, e := s.Funding(q)
	if e != nil || held.HeldTrial == nil || held.TrialNet != nil || held.Proposed.Total != 21 || held.Proposed.BeforeAvailable != 14 {
		t.Fatal(e, held)
	}
	distinct, e := s.funding(q, true)
	if e != nil || !distinct.DistinctTrial || !distinct.IncludeAwaitingExpenses || distinct.Proposed.BeforeAvailable != 14 || distinct.Proposed.Total != 15 {
		t.Fatal(e, distinct)
	}
	q.TrialNet = nil
	q.ExcludeEstimatedIncome = true
	r, e := s.Funding(q)
	if e != nil || r.Proposed.BeforeAvailable != 14 || r.Proposed.Total != 27 || r.ExcludedCount != 1 || !reflect.DeepEqual(before, s) {
		t.Fatal(e, r)
	}
}

func TestOverflowLeavesPendingTrialUntouched(t *testing.T) {
	s := fundingFixture()
	s.Schedule.Rules = []Series{cardSeries("pending")}
	s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-02-15", Amount: 4}}
	plan, err := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range plan.Rows {
		s.Facts = append(s.Facts, r.Fact)
	}
	s.Facts = append(s.Facts, Fact{"small", "単発", s.Start, yen(-1), "unknown"}, Fact{"large", "単発", s.End, yen(-math.MaxInt64), "unknown"})
	before, err := s.base()
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.base()
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{"previous": true}
	if _, _, err = s.pendingThrough(events, true, nil, flags, s.End); err != ErrLimit {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, before) || len(flags) != 1 || !flags["previous"] {
		t.Fatal("試算の一部が残っています", flags)
	}
}
