package consult

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func fundingFixture() Snapshot {
	return Snapshot{Version: "v", Opening: 10, Anchor: 15, Start: "2032-02-13", End: "2032-03-17", Facts: []Fact{
		{ID: "pay", Category: "給与", Date: "2032-02-15", Yen: yen(6), Confidence: "estimated"},
		{ID: "later", Category: "固定費", Date: "2032-03-15", Yen: yen(-5), Confidence: "confirmed"},
	}, Budgets: []Budget{{"home", "日用品", "2032-02-13", "2032-02-14", 23, 3, "dated", "2032-02-13"}}}
}
func TestFundingMovesOnlyUnspent(t *testing.T) {
	s := fundingFixture()
	initial := clone(s)
	q := FundingRequest{Version: "v", AvailableFrom: "2032-02-16", Moves: []Deferral{{"home", "2032-02-16", 12, 2}}}
	r, e := s.Funding(q)
	if e != nil {
		t.Fatal(e)
	}
	a, b := r.Current, r.Proposed
	if a.Total != 10 || a.BeforeAvailable != 10 || a.Periods[0].FirstGap != "2032-02-13" || a.Periods[1].Additional != 0 || a.Periods[2].Additional != 0 || len(a.Deadlines) != 1 {
		t.Fatal(a)
	}
	if b.Total != 11 || b.BeforeAvailable != 0 || b.Periods[0].FirstGap != "" || b.Periods[0].Closing != 2 || b.Periods[1].Additional != 6 || b.Periods[2].Additional != 5 || b.Periods[2].Closing != -11 {
		t.Fatal(b)
	}
	want := []Deadline{{Date: "2032-02-16", Additional: 6, Cumulative: 6}, {Date: "2032-03-15", Additional: 5, Cumulative: 11}}
	if !reflect.DeepEqual(b.Deadlines, want) || !reflect.DeepEqual(initial, s) {
		t.Fatal(b.Deadlines)
	}
}
func TestFundingDailyMultiple(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"food", "食費", "2032-02-13", "2032-02-14", 9, 0, "daily", ""})
	q := FundingRequest{Version: "v", Moves: []Deferral{{"food", "2032-03-01", 9, 0}, {"home", "2032-02-15", 20, 0}}}
	r, e := s.Funding(q)
	if e != nil || r.Current.Periods[0].Closing != -19 || r.Proposed.Periods[0].Closing != 10 || r.Proposed.Periods[2].Closing != r.Current.Periods[2].Closing || len(r.Proposed.DebitRisks) != 1 || r.Proposed.DebitRisks[0].Additional != 10 {
		t.Fatal(r, e)
	}
	s.Opening = 100
	ok, e := s.Funding(q)
	if e != nil || ok.Current.Total != 0 || len(ok.Proposed.Deadlines) != 0 || ok.Proposed.Periods[0].FirstGap != "" {
		t.Fatal(e)
	}
}
func TestFundingReject(t *testing.T) {
	s := fundingFixture()
	for _, m := range []Deferral{
		{"home", "2032-03-18", 5, 0}, {"home", "2032-02-13", 1, 0}, {"home", "2032-02-30", 1, 0}, {"home", "2032-02-14", 21, 0}, {"home", "2032-02-14", 1, -2}, {"home", "2032-02-14", 0, 0}, {"missing", "2032-02-14", 1, 0},
	} {
		if _, e := s.Funding(FundingRequest{Version: "v", Moves: []Deferral{m}}); !errors.Is(e, ErrChange) {
			t.Fatal(m, e)
		}
	}
	m := Deferral{"home", "2032-02-14", 1, 0}
	if _, e := s.Funding(FundingRequest{Version: "v", Moves: []Deferral{m, m}}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
}
func TestFundingTransport(t *testing.T) {
	b, e := NewBook(fundingFixture())
	if e != nil {
		t.Fatal(e)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return b, nil
	}, nil)
	body := `{"Version":"v","Moves":[{"BudgetID":"home","Amount":10,"Payment":"2032-02-16"}]}`
	for input, code := range map[string]int{body: 200, `{"Version":"old"}`: 409, `{"Version":"v","Moves":[{}]}`: 422, `{"Version":"v","Save":true}`: 400} {
		w := request(h, "consult/funding", input)
		if w.Code != code {
			t.Fatal(input, w.Code)
		}
	}
	reply, e := b.Snapshot().Discuss(context.Background(), "手取り", func(_ context.Context, t Turn) (string, error) {
		if len(t.History) == 0 {
			return `{"Funding":` + body + `}`, nil
		}
		var result FundingResult
		if err := json.Unmarshal([]byte(t.History[0].Result), &result); err != nil || result.Proposed.Periods[0].Closing != 0 {
			return "", ErrStep
		}
		return `{"Answer":"試算"}`, nil
	})
	if e != nil || len(reply.Funding) != 1 || len(reply.Proposals) != 0 || !reflect.DeepEqual(b.Snapshot(), fundingFixture()) {
		t.Fatal(e)
	}
}

func TestDelayedIncome(t *testing.T) {
	s := fundingFixture()
	s.Opening = 21
	s.Facts = append(s.Facts, Fact{ID: "due", Category: "固定費", Date: "2032-02-15", Yen: yen(-7), Confidence: "confirmed"}, Fact{ID: "unknown", Category: "給与", Date: "2032-02-15", Yen: yen(99), Confidence: "unknown"}, Fact{ID: "cost", Category: "費用", Date: "2032-02-15", Yen: yen(-1), Confidence: "estimated"})
	initial := clone(s)
	q := FundingRequest{Version: "v", AvailableFrom: "2032-02-16", Delays: []IncomeDelay{{FactID: "pay", Date: "2032-02-16"}}}
	r, e := s.Funding(q)
	if e != nil || r.Current.Total != 6 || r.Proposed.Total != 7 || r.Proposed.BeforeAvailable != 7 || r.Proposed.Deadlines[0].Date != "2032-02-15" || r.Proposed.Periods[1].Closing != r.Current.Periods[1].Closing || r.Delays[0].Original != "2032-02-15" {
		t.Fatal(e, r)
	}
	q.Delays = []IncomeDelay{{FactID: "pay", Exclude: true}}
	q.Moves = []Deferral{{BudgetID: "home", Payment: "2032-02-17", Amount: 10, Fee: 1}}
	r, e = s.Funding(q)
	if e != nil || r.Proposed.Total != 13 || r.Proposed.BeforeAvailable != 0 || r.Proposed.Deadlines[0].Date != "2032-02-17" || !reflect.DeepEqual(initial, s) {
		t.Fatal(e, r)
	}
	for _, d := range []IncomeDelay{{"unknown", "", true}, {"cost", "", true}, {"due", "", true}, {"pay", "", false}, {"pay", "2032-02-15", false}, {"pay", "2032-02-30", false}, {"pay", "2032-03-18", false}, {"pay", "2032-02-16", true}} {
		if _, err := s.Funding(FundingRequest{Version: "v", Delays: []IncomeDelay{d}}); !errors.Is(err, ErrChange) {
			t.Fatal(d, err)
		}
	}
	q.Delays = append(q.Delays, q.Delays[0])
	if _, err := s.Funding(q); !errors.Is(err, ErrChange) {
		t.Fatal(err)
	}
}

func TestDelayEligibleIncome(t *testing.T) {
	s := fundingFixture()
	s.AsOf = s.Start + "T00:00:00+09:00"
	s.BalanceSource = "fixture"
	s.Facts = append(s.Facts,
		Fact{ID: "bank", Category: "給与", Date: s.Start, Yen: yen(200), Confidence: "confirmed"},
		Fact{ID: "matched", Category: "給与", Date: s.Start, Yen: yen(200), Confidence: "estimated"},
		Fact{ID: "cleared", Category: "給与", Date: s.Start, Yen: yen(5), Confidence: "confirmed"},
		Fact{ID: "bonus", Category: "賞与", Date: s.Start, Yen: yen(20), Confidence: "estimated"},
		Fact{ID: "later-pay", Category: "給与", Date: "2032-03-15", Yen: yen(50), Confidence: "confirmed"},
		Fact{ID: "past", Category: "給与", Date: "2032-02-12", Yen: yen(50), Confidence: "estimated"},
		Fact{ID: "undated", Category: "給与", Date: "", Yen: yen(50), Confidence: "unknown"})
	s.Evidence = map[string]Evidence{"cleared": {Included: true}}
	s.linked = map[string]string{"matched": "bank"}
	o, e := s.Cashflow()
	if e != nil || len(o.EstimatedIncome) != 2 || o.EstimatedIncome[0].ID != "bonus" || o.EstimatedIncome[1].ID != "pay" {
		t.Fatal(o.EstimatedIncome, e)
	}
	data, e := s.Select(Query{"estimated_income", s.Start, s.End, "給与"})
	if e != nil || len(data.Facts) != 1 || data.Facts[0].ID != "pay" {
		t.Fatal(data, e)
	}
	for _, id := range []string{"bank", "matched", "cleared", "later-pay", "past", "undated"} {
		if _, e := s.Funding(FundingRequest{Version: "v", Delays: []IncomeDelay{{FactID: id, Exclude: true}}}); !errors.Is(e, ErrChange) {
			t.Fatal(id, e)
		}
	}
	r, e := s.Funding(FundingRequest{Version: "v", Delays: []IncomeDelay{{FactID: "bonus", Exclude: true}, {FactID: "pay", Date: "2032-03-01"}}})
	if e != nil || len(r.Delays) != 2 || r.Current.Periods[0].Closing-r.Proposed.Periods[0].Closing != 20 {
		t.Fatal(r, e)
	}
}

func TestExcludeEstimatedIncome(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts,
		Fact{ID: "private-bonus", Category: "private-category", Date: s.Start, Yen: yen(13), Confidence: "estimated"},
		Fact{ID: "fixed", Category: "振替", Date: s.Start, Yen: yen(-4), Confidence: "estimated"},
		Fact{ID: "paid", Category: "給与", Date: "2032-02-14", Yen: yen(3), Confidence: "confirmed"},
		Fact{ID: "linked", Category: "給与", Date: "2032-02-14", Yen: yen(3), Confidence: "estimated"},
		Fact{ID: "unknown", Category: "未定", Date: "", Yen: yen(100), Confidence: "unknown"},
		Fact{ID: "past", Category: "過去", Date: "2032-02-12", Yen: yen(100), Confidence: "estimated"})
	s.linked = map[string]string{"linked": "paid"}
	s.Budgets = append(s.Budgets, Budget{"food", "食費", s.Start, "2032-02-14", 7, 2, "daily", ""})
	initial := clone(s)
	q := FundingRequest{Version: s.Version, ExcludeEstimatedIncome: true, AvailableFrom: "2032-02-15"}
	r, e := s.Funding(q)
	// 初日の食費は未使用分を2日間に分けた3円。初日の不足17円は翌日に1円縮小する。
	if e != nil || !r.ExcludeEstimatedIncome || r.ExcludedCount != 2 || len(r.Delays) != 0 || r.Proposed.Total != 21 || r.Proposed.BeforeAvailable != 17 || r.Proposed.Periods[0].Closing != -16 || r.Proposed.Deadlines[0].Date != s.Start {
		t.Fatal(r, e)
	}
	if !reflect.DeepEqual(initial, s) {
		t.Fatal("modified snapshot")
	}
	q.Moves = []Deferral{{BudgetID: "home", Amount: 12, Fee: 1, Payment: "2032-02-17"}}
	shifted, e := s.Funding(q)
	if e != nil || shifted.Proposed.Total != 22 || shifted.Proposed.BeforeAvailable != 5 {
		t.Fatal(shifted, e)
	}
	q.Delays = []IncomeDelay{{FactID: "pay", Exclude: true}}
	if _, e = s.Funding(q); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	q.ExcludeEstimatedIncome = false
	q.Delays = append(q.Delays, IncomeDelay{FactID: "private-bonus", Exclude: true})
	individual, e := s.Funding(q)
	if e != nil || !reflect.DeepEqual(individual.Proposed, shifted.Proposed) {
		t.Fatal(e, individual)
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return b, nil
	}, nil)
	w := request(h, "consult/funding", `{"Version":"v","ExcludeEstimatedIncome":true}`)
	if w.Code != 200 || strings.Contains(w.Body.String(), "private-") || !strings.Contains(w.Body.String(), `"ExcludedCount":2`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestNoEstimatedIncome(t *testing.T) {
	s := fundingFixture()
	s.Facts[0].Confidence = "confirmed"
	r, e := s.Funding(FundingRequest{Version: s.Version, ExcludeEstimatedIncome: true})
	if e != nil || r.ExcludedCount != 0 || !r.ExcludeEstimatedIncome || !reflect.DeepEqual(r.Current, r.Proposed) {
		t.Fatal(r, e)
	}
}

func TestPendingCardsAndAvailableDay(t *testing.T) {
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
	before := clone(s)
	q := FundingRequest{Version: s.Version, ExcludeEstimatedIncome: true, SeparatePendingCards: true, Moves: []Deferral{{"home", "2032-02-16", 12, 2}}}
	for _, tc := range []struct {
		day               string
		current, proposed int64
	}{
		{"2032-02-15", 10, 0}, {"2032-02-16", 10, 22}, {"2032-02-17", 10, 36}, {"2032-03-16", 13, 41},
	} {
		q.AvailableFrom = tc.day
		r, err := s.Funding(q)
		if err != nil || r.Current.Total != 13 || r.Proposed.Total != 41 || r.Current.BeforeAvailable != tc.current || r.Proposed.BeforeAvailable != tc.proposed || r.ExcludedCount != 1 || r.PendingAmount != 20 || r.PendingCount != 1 {
			t.Fatal(tc, r, err)
		}
	}
	q.SeparatePendingCards = false
	r, err := s.Funding(q)
	if err != nil || r.Proposed.Total != 21 || r.PendingCount != 0 || r.PendingAmount != 0 || !reflect.DeepEqual(before, s) {
		t.Fatal(r, err)
	}
}

func TestTrialNet(t *testing.T) {
	s := fundingFixture()
	before := clone(s)
	for _, tc := range []struct {
		day               string
		net, early, total int64
	}{
		{"2032-02-13", 8, 0, 2}, {"2032-02-14", 8, 10, 10}, {"2032-02-13", 11, 0, 0}, {"2032-03-17", 11, 10, 10},
	} {
		q := FundingRequest{Version: s.Version, AvailableFrom: tc.day, TrialNet: yen(tc.net)}
		r, err := s.Funding(q)
		if err != nil || r.Current.Total != 10 || r.Proposed.BeforeAvailable != tc.early || r.Proposed.Total != tc.total || r.TrialNet == nil || *r.TrialNet != tc.net || r.Proposed.Periods[2].Closing != tc.net-9 {
			t.Fatal(tc, r, err)
		}
		if tc.day == s.Start && (len(r.Proposed.DebitRisks) == 0 || r.Proposed.DebitRisks[0].Additional != 10) {
			t.Fatal(r.Proposed)
		}
	}
	for _, q := range []FundingRequest{{TrialNet: yen(1)}, {TrialNet: yen(-1), AvailableFrom: s.Start}, {TrialNet: yen(0), AvailableFrom: s.Start}, {TrialNet: yen(1000000000), AvailableFrom: s.Start}, {TrialNet: yen(5), AvailableFrom: "2032-03-18"}, {TrialNet: yen(5), AvailableFrom: "2032-02-12"}} {
		q.Version = s.Version
		if _, err := s.Funding(q); !errors.Is(err, ErrChange) {
			t.Fatal(q, err)
		}
	}
	r, err := s.Funding(FundingRequest{Version: s.Version, TrialNet: yen(4), AvailableFrom: "2032-02-15", ExcludeEstimatedIncome: true, Moves: []Deferral{{"home", "2032-02-16", 12, 2}}})
	if err != nil || r.ExcludedCount != 1 || r.Proposed.Total != 13 || r.Proposed.BeforeAvailable != 0 || !reflect.DeepEqual(before, s) {
		t.Fatal(r, err)
	}
}

func TestTrialOverlap(t *testing.T) {
	s := fundingFixture()
	before := clone(s)
	q := FundingRequest{Version: s.Version, AvailableFrom: "2032-02-15", TrialNet: yen(6)}
	check := func(want bool) {
		t.Helper()
		r, err := s.Funding(q)
		if err != nil || (r.HeldTrial != nil) != want || (r.TrialNet != nil) == want || r.DistinctTrial {
			t.Fatal(r, err)
		}
	}
	check(true)
	q.Delays = []IncomeDelay{{FactID: "pay", Date: "2032-02-16"}}
	check(true)
	q.AvailableFrom = "2032-02-16"
	check(true)
	q.Delays = nil
	check(false)
	q.AvailableFrom = "2032-02-15"
	q.ExcludeEstimatedIncome = true
	check(false)
	q.ExcludeEstimatedIncome = false
	if !reflect.DeepEqual(before, s) {
		t.Fatal("試算で家計が変わりました")
	}
	s.Facts[0].Confidence = "unknown"
	check(false)
	s.Facts[0].Confidence = "confirmed"
	s.AsOf = "2032-02-15T12:00:00+09:00"
	s.BalanceSource = "test"
	s.ForecastStart = q.AvailableFrom
	s.Evidence = map[string]Evidence{"pay": {Included: true}}
	check(true)
}

func TestTrialCheckOnlyInUserEndpoint(t *testing.T) {
	s := fundingFixture()
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return b, nil
	}, nil)
	raw := `{"Version":"v","AvailableFrom":"2032-02-15","TrialNet":6`
	check := func(body string) FundingResult {
		t.Helper()
		w := request(h, "consult/funding", body)
		var r FundingResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil {
			t.Fatal(w.Code, w.Body)
		}
		return r
	}
	held := check(raw + "}")
	if held.HeldTrial == nil || *held.HeldTrial != 6 || held.TrialNet != nil || !reflect.DeepEqual(held.Current, held.Proposed) {
		t.Fatal(held)
	}
	distinct := raw + `,"DistinctTrial":true}`
	result := check(distinct)
	if !result.DistinctTrial || result.HeldTrial != nil || *result.TrialNet != 6 || result.Proposed.Periods[1].Closing != result.Current.Periods[1].Closing+6 {
		t.Fatal(result)
	}
	if _, err := parseStep(`{"Funding":` + distinct + "}"); !errors.Is(err, ErrStep) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body string
		code int
	}{
		{strings.Replace(distinct, `"v"`, `"old"`, 1), 409},
		{strings.Replace(distinct, "Net\":6", "Net\":7", 1), 422},
		{`{"Version":"v","DistinctTrial":true}`, 422},
	} {
		if w := request(h, "consult/funding", tc.body); w.Code != tc.code {
			t.Fatal(w.Code, tc)
		}
	}
	reply, err := s.Discuss(t.Context(), "副業", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) > 0 {
			t.Fatal("保留時はアプリから本人に確認する")
		}
		return `{"Funding":` + raw + "}}", nil
	})
	if err != nil || len(reply.Funding) != 1 || len(reply.Sources) != 1 || !strings.Contains(reply.Text, "加算していません") || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal(err, reply)
	}
}

func TestCardMonthFunding(t *testing.T) {
	s := fundingFixture()
	a, b := cardSeries("one"), cardSeries("two")
	a.Last = "2032-03-01"
	b.Card = "B"
	b.Yen = -7
	s.Schedule.Rules = []Series{a, b}
	s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-02-16", Amount: 4}, {Card: "A", Payment: "2032-03-16", Amount: 5}, {Card: "B", Payment: "2032-02-16", Amount: 8}}
	plan, e := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range plan.Rows {
		s.Facts = append(s.Facts, r.Fact)
	}
	s.Facts = append(s.Facts, Fact{ID: "pending-net", Category: "見本入金", Date: "", Yen: yen(20), Confidence: "unknown"}, Fact{ID: "missing", Category: "未確認", Date: "", Yen: nil, Confidence: "unknown"})
	before := clone(s)
	for _, tc := range []struct {
		scope         *CardMonth
		count         int
		amount, early int64
	}{
		// 2月15日の入金6円は、16日より前の追加不足を最大6円減らす。
		{nil, 3, 47, 21}, {&CardMonth{"A", "2032-02"}, 1, 20, 14}, {&CardMonth{"B", "2032-02"}, 1, 7, 1}, {&CardMonth{"A", "2032-03"}, 1, 20, 0}, {&CardMonth{"B", "2032-03"}, 0, 0, 0},
	} {
		q := FundingRequest{Version: s.Version, SeparatePendingCards: true, PendingScope: tc.scope, AvailableFrom: "2032-02-16"}
		r, err := s.Funding(q)
		if err != nil || !reflect.DeepEqual(r.PendingScope, tc.scope) || r.PendingCount != tc.count || r.PendingAmount != tc.amount || r.Proposed.Total-r.Current.Total != tc.amount || r.Proposed.BeforeAvailable-r.Current.BeforeAvailable != tc.early {
			t.Fatal(tc, r, err)
		}
		if r.UnknownFacts != 5 || r.Unknown != (RoomUnknown{Income: 1, Debit: 3, MissingAmount: 1, Undated: 2}) {
			t.Fatal(r.Unknown)
		}
		rows, err := s.evidenceRows(EvidenceRequest{Version: s.Version, Query: Query{Kind: "room_unknown"}, SeparatePendingCards: true, PendingScope: tc.scope})
		if err != nil || len(rows) != r.UnknownFacts {
			t.Fatal(err, rows)
		}
		count, amount := 0, int64(0)
		for _, row := range rows {
			if !row.TrialDebit {
				continue
			}
			if row.Yen == nil || *row.Yen >= 0 || row.Confidence != "unknown" || tc.scope != nil && !strings.HasPrefix(row.Date, tc.scope.Month) {
				t.Fatal(row)
			}
			count++
			amount -= *row.Yen
		}
		if count != r.PendingCount || amount != r.PendingAmount {
			t.Fatal(rows, r)
		}
		q.ExcludeEstimatedIncome = true
		combined, err := s.Funding(q)
		if err != nil || combined.Proposed.Total != r.Proposed.Total+6 || combined.PendingAmount != tc.amount {
			t.Fatal(tc, combined, err)
		}
	}
	for _, scope := range []CardMonth{{"", "2032-02"}, {"A", "2032-2"}, {"A", "2032-01"}, {"A", "2032-04"}, {"A", "2032-13"}, {"A", ""}} {
		if _, e := s.Funding(FundingRequest{Version: s.Version, SeparatePendingCards: true, PendingScope: &scope}); !errors.Is(e, ErrChange) {
			t.Fatal(scope, e)
		}
	}
	if _, e := s.Funding(FundingRequest{Version: s.Version, PendingScope: &CardMonth{"A", "2032-02"}}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(s, before) {
		t.Fatal("試算で家計が変更されました")
	}
}
