package consult

import (
	"errors"
	"testing"
)

func TestReconcileOrders(t *testing.T) {
	for _, csvFirst := range []bool{true, false} {
		for _, same := range []bool{true, false} {
			b, e := NewBook(Snapshot{Version: "v", Opening: 100, Anchor: 1, Start: "2032-02-01", End: "2032-02-29"})
			if e != nil {
				t.Fatal(e)
			}
			csv := Candidate{Fact: Fact{ID: "csv/test", Category: "銀行", Date: "2032-02-15", Yen: yen(-25), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "銀行"}}
			bill := Bill{Card: "A", Payment: csv.Fact.Date, Amount: 25, Confirmed: true}
			preview := func(useCSV bool, d ...Decision) (string, []Pair, error) {
				t.Helper()
				v := b.Snapshot().Version
				if useCSV {
					r, e := b.ReviewFacts(Intake{Version: v, Rows: []Candidate{csv}, Decisions: d})
					return r.ID, r.Pairs, e
				}
				r, e := b.ReviewSchedule(ScheduleInput{Version: v, Bills: []Bill{bill}, Decisions: d})
				return r.ID, r.Pairs, e
			}
			save := func(id string, want int64) {
				t.Helper()
				if id == "" {
					t.Fatal("missing review")
				}
				v := b.Snapshot().Version
				r, e := b.Import(ConfirmImport{id, v, "op" + v})
				if e != nil || r.Current.Forecast.Days[28].Closing != want {
					t.Fatal("closing", want, e)
				}
			}
			id, _, e := preview(csvFirst)
			if e != nil {
				t.Fatal(e)
			}
			save(id, 75)
			id, p, e := preview(!csvFirst)
			if id != "" || len(p) != 1 || !p[0].CanLink || e != nil {
				t.Fatal("missing pair", e)
			}
			d := Decision{CSV: p[0].CSV.ID, Scheduled: p[0].Scheduled.ID, Choice: "distinct"}
			if same {
				d.Choice = "same"
			}
			if _, _, e := preview(!csvFirst, d, d); !errors.Is(e, ErrCandidate) {
				t.Fatal("duplicate", e)
			}
			id, _, e = preview(!csvFirst, d)
			if e != nil {
				t.Fatal(e)
			}
			want := int64(50)
			if same {
				want = 75
			}
			save(id, want)
			for _, useCSV := range []bool{true, false} {
				if id, p, e := preview(useCSV); id != "" || len(p) > 0 || e != nil {
					t.Fatal("repeat", e)
				}
			}
			if same {
				d.Choice = "distinct"
			} else {
				d.Choice = "same"
			}
			if _, _, e := preview(csvFirst, d); !errors.Is(e, ErrCandidate) {
				t.Fatal("unrelated override", e)
			}
			if !same {
				continue
			}
			if csvFirst {
				bill.Amount = 28
			} else {
				csv.Fact.Yen = yen(-28)
			}
			if id, p, e := preview(!csvFirst); id != "" || len(p) != 1 || p[0].CanLink || e != nil {
				t.Fatal("changed payment", e)
			}
			id, _, e = preview(!csvFirst, d)
			if e != nil {
				t.Fatal(e)
			}
			save(id, 47)
		}
	}
}

func TestSingleLink(t *testing.T) {
	a := Fact{ID: "csv/a", Date: "2032-02-15", Yen: yen(-10), Confidence: "confirmed"}
	b, c := a, a
	b.ID = "bill/b"
	c.ID = "series/c"
	s := Snapshot{Facts: []Fact{a, b, c}}
	if _, e := s.reconcile([]Decision{{CSV: a.ID, Scheduled: b.ID, Choice: "same"}, {CSV: a.ID, Scheduled: c.ID, Choice: "same"}}); !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
	s.Facts[0].Confidence = "estimated"
	if p, e := s.reconcile(nil); e != nil || len(p) != 2 || p[0].CanLink {
		t.Fatal(e)
	}
}

func TestIncomeReconcileOrdersAndRestore(t *testing.T) {
	for _, csvFirst := range []bool{false, true} {
		for _, same := range []bool{false, true} {
			for _, confidence := range []string{"estimated", "confirmed"} {
				primary, backup := privateDir(t), privateDir(t)
				seed := Snapshot{Version: "v", Opening: 100, Start: "2032-04-01", End: "2032-04-30", Anchor: 15}
				b, e := OpenLocalBook(primary, backup, seed)
				if e != nil {
					t.Fatal(e)
				}
				plan := Candidate{Fact: Fact{ID: "manual/pay", Category: "給与", Date: "2032-04-14", Yen: yen(50), Confidence: confidence}, Evidence: Evidence{Source: "本人"}, Select: true}
				csv, e := seed.ParseCSV(CSVInput{"v", header + "bank,test,one,2032-04-16,52,給与,confirmed,false\n"})
				if e != nil {
					t.Fatal(e)
				}
				actual := csv.Rows[0].Candidate
				actual.Select = true
				first, second := plan, actual
				if csvFirst {
					first, second = second, first
				}
				review := func(c Candidate, decisions ...Decision) Review {
					t.Helper()
					r, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Rows: []Candidate{c}, Decisions: decisions})
					if e != nil {
						t.Fatal(e)
					}
					return r
				}
				save := func(r Review) {
					t.Helper()
					if r.ID == "" {
						t.Fatal("missing review")
					}
					for range 2 {
						if _, e := b.Import(ConfirmImport{r.ID, r.Version, r.ID}); e != nil {
							t.Fatal(e)
						}
					}
				}
				save(review(first))
				r := review(second)
				if len(r.Pairs) != 1 || !r.Pairs[0].CanLink || r.ID != "" {
					t.Fatal(r.Pairs, r.ID)
				}
				d := Decision{CSV: actual.Fact.ID, Scheduled: plan.Fact.ID, Choice: "distinct"}
				if same {
					d.Choice = "same"
				}
				r = review(second, d)
				if (len(r.MatchedIncome) == 1) != same {
					t.Fatal("preview", r.MatchedIncome)
				}
				b.Discard(r.ID)
				if len(b.Snapshot().Facts) != 1 {
					t.Fatal("discard changed state")
				}
				save(review(second, d))
				b, e = OpenLocalBook(primary, backup, seed)
				if e != nil {
					t.Fatal(e)
				}
				s := b.Snapshot()
				o, e := s.Cashflow()
				if e != nil {
					t.Fatal(e)
				}
				want := int64(202)
				if same {
					want = 152
				}
				if o.Planned.Days[29].Closing != want || o.Required.Days[29].Closing != want || same && (o.Planned.Days[13].Closing != 100 || len(o.EstimatedIncome) != 0 || len(o.BeforePaydays) != 1 || o.BeforePaydays[0].Payday != "2032-04-16") {
					t.Fatal(csvFirst, same, confidence, o.BeforePaydays, o.Planned.Days[29])
				}
				ledger, e := s.Ledger()
				if e != nil || ledger.Periods[1].Income != 52 || same && ledger.Periods[0].Income != 0 {
					t.Fatal(ledger, e)
				}
				if rr := review(actual); rr.ID != "" || len(rr.Pairs) != 0 {
					t.Fatal("duplicate or repeated prompt")
				}
				actual.Fact.Yen = yen(53)
				if r := review(actual); len(r.Pairs) != 1 || r.ID != "" {
					t.Fatal("correction needs review")
				}
			}
		}
	}
}

func TestIncomeMatchingBoundaries(t *testing.T) {
	scheduled := Fact{ID: "manual/1", Category: "給与", Date: "2032-03-15", Yen: yen(10), Confidence: "estimated"}
	actual := Fact{ID: "csv/test", Category: "振込", Date: "2032-03-22", Yen: yen(10), Confidence: "confirmed"}
	s := Snapshot{Version: "v", Start: "2032-03-01", End: "2032-03-31", Anchor: 15, Facts: []Fact{scheduled, actual}}
	d := Decision{CSV: actual.ID, Scheduled: scheduled.ID, Choice: "same"}
	if p, e := s.reconcileRows([]Decision{d}, map[string]bool{actual.ID: true}); e != nil || len(p) > 0 {
		t.Fatal(p, e)
	}
	o, e := s.Cashflow()
	if e != nil || len(o.BeforePaydays) != 1 || o.BeforePaydays[0].Payday != actual.Date {
		t.Fatal(o.BeforePaydays, e)
	}
	s.Facts[1].Date = "2032-03-23"
	if p, e := s.reconcileRows(nil, map[string]bool{actual.ID: true}); e != nil || len(p) != 1 || p[0].CanLink {
		t.Fatal(p, e)
	}
	actual.Yen = yen(11)
	if incomeMatch(actual, scheduled) {
		t.Fatal("both differ")
	}
	actual.Date = scheduled.Date
	actual.Yen = scheduled.Yen
	s.Facts = []Fact{scheduled}
	s.linked = nil
	s.decisions = nil
	r, _, _, e := s.inspect(Intake{Version: "v", Rows: []Candidate{{Fact: actual, Select: true, Evidence: Evidence{Source: "bank/test"}}}})
	if e != nil || len(r.Pairs) != 1 || len(r.Rows[0].Matches) != 0 {
		t.Fatal(r.Pairs, e)
	}
}

func TestRecurringIncomeReconciliation(t *testing.T) {
	for _, csvFirst := range []bool{false, true} {
		primary, backup := privateDir(t), privateDir(t)
		seed := Snapshot{Version: "v", Opening: 100, Start: "2032-04-01", End: "2032-06-30", Anchor: 15}
		b, e := OpenLocalBook(primary, backup, seed)
		if e != nil {
			t.Fatal(e)
		}
		csv, e := seed.ParseCSV(CSVInput{"v", header + "bank,test,one,2032-05-14,52,給与,confirmed,false\n"})
		if e != nil {
			t.Fatal(e)
		}
		actual := csv.Rows[0].Candidate
		actual.Select = true
		rule := Series{ID: "pay", Category: "給与", First: "2032-04-15", Every: 1, Yen: 50}
		choice := Decision{CSV: actual.Fact.ID, Scheduled: "series/pay/2032-05", Choice: "same"}
		preview := func(bank bool, decisions ...Decision) ScheduleReview {
			t.Helper()
			v := b.Snapshot().Version
			if bank {
				r, e := b.ReviewFacts(Intake{Version: v, Rows: []Candidate{actual}, Decisions: decisions})
				if e != nil {
					t.Fatal(e)
				}
				return ScheduleReview{ID: r.ID, Version: r.Version, Pairs: r.Pairs, MatchedIncome: r.MatchedIncome}
			}
			r, e := b.ReviewSchedule(ScheduleInput{Version: v, Rules: []Series{rule}, Decisions: decisions})
			if e != nil {
				t.Fatal(e)
			}
			return r
		}
		save := func(r ScheduleReview) {
			t.Helper()
			if r.ID == "" {
				t.Fatal("no preview", r.Pairs)
			}
			if _, e := b.Import(ConfirmImport{r.ID, r.Version, r.ID}); e != nil {
				t.Fatal(e)
			}
		}
		save(preview(csvFirst))
		if r := preview(!csvFirst); r.ID != "" || len(r.Pairs) != 1 || r.Pairs[0].Scheduled.ID != choice.Scheduled {
			t.Fatal(r.Pairs)
		}
		r := preview(!csvFirst, choice)
		if len(r.MatchedIncome) != 1 || r.MatchedIncome[0].CSV.Date != "2032-05-14" {
			t.Fatal(r.MatchedIncome)
		}
		save(r)
		check := func() {
			t.Helper()
			s := b.Snapshot()
			flow, e := s.Cashflow()
			if e != nil {
				t.Fatal(e)
			}
			days := flow.Planned.Days
			if days[42].Closing != 150 || days[43].Closing != 202 || days[44].Closing != 202 || days[75].Closing != 252 || len(flow.EstimatedIncome) != 2 {
				t.Fatal(days[42], days[43], days[44], days[75], flow.EstimatedIncome)
			}
		}
		b, e = OpenLocalBook(primary, backup, seed)
		if e != nil {
			t.Fatal(e)
		}
		check()
		if r := preview(false); r.ID != "" || len(r.Pairs)+len(r.MatchedIncome) != 0 {
			t.Fatal("repeat", r.ID, r.Pairs)
		}
		rule.Exceptions = map[string]Adjustment{"2032-05": {Yen: yen(51)}}
		if r := preview(false); r.ID != "" || len(r.Pairs) != 1 || !r.Pairs[0].CanLink {
			t.Fatal("changed amount", r.Pairs)
		}
		save(preview(false, choice))
		check()
		rule.Exceptions["2032-05"] = Adjustment{Skip: true}
		save(preview(false))
		check()
		if len(b.Snapshot().linked) != 0 {
			t.Fatal("orphaned link")
		}
	}
}

func TestManualDebitRoundTrip(t *testing.T) {
	for _, csvFirst := range []bool{true, false} {
		for _, same := range []bool{true, false} {
			seed := Snapshot{Version: "initial", Opening: 100, Start: "2032-04-01", End: "2032-04-30", Anchor: 15}
			primary, backup := privateDir(t), privateDir(t)
			b, e := OpenLocalBook(primary, backup, seed)
			if e != nil {
				t.Fatal(e)
			}
			csv, e := seed.ParseCSV(CSVInput{"initial", header + "bank,demo,one,2032-04-10,-24,振替,confirmed,false\n"})
			if e != nil {
				t.Fatal(e)
			}
			actual := csv.Rows[0].Candidate
			actual.Select = true
			manual := Candidate{Fact: Fact{ID: "manual/bill", Category: "固定費", Date: "2032-04-10", Yen: yen(-24), Confidence: "estimated"}, Evidence: Evidence{Source: "本人"}, Select: true}
			first, second := manual, actual
			if csvFirst {
				first, second = second, first
			}
			preview := func(c Candidate, d ...Decision) Review {
				t.Helper()
				r, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Rows: []Candidate{c}, Decisions: d})
				if e != nil {
					t.Fatal(e)
				}
				return r
			}
			save := func(r Review) {
				t.Helper()
				if r.ID == "" {
					t.Fatal("missing preview", r.Rows, r.Pairs)
				}
				for range 2 {
					if _, e := b.Import(ConfirmImport{r.ID, r.Version, r.ID}); e != nil {
						t.Fatal(e)
					}
				}
			}
			save(preview(first))
			if r := preview(second); r.ID != "" || len(r.Pairs) != 1 || !r.Pairs[0].CanLink || len(r.Rows[0].Matches) != 0 {
				t.Fatal("review", r)
			}
			d := Decision{CSV: actual.Fact.ID, Scheduled: manual.Fact.ID, Choice: "distinct"}
			if same {
				d.Choice = "same"
			}
			r := preview(second, d)
			if (len(r.MatchedDebits) == 1) != same || len(r.MatchedIncome) != 0 {
				t.Fatal(r.MatchedDebits)
			}
			b.Discard(r.ID)
			if len(b.Snapshot().Facts) != 1 {
				t.Fatal("discard")
			}
			save(preview(second, d))
			b, e = OpenLocalBook(primary, backup, seed)
			if e != nil {
				t.Fatal(e)
			}
			s := b.Snapshot()
			flow, e := s.Cashflow()
			if e != nil {
				t.Fatal(e)
			}
			ledger, e := s.Ledger()
			if e != nil {
				t.Fatal(e)
			}
			count := 2
			if same {
				count = 1
			}
			if len(ledger.Payments) != count || flow.Planned.Days[9].Closing != 100-int64(count)*24 || flow.Required.Days[9].Closing != 100-int64(count)*24 {
				t.Fatal(ledger.Payments, flow.Planned.Days[9])
			}
			if r := preview(actual); r.ID != "" || len(r.Pairs) > 0 {
				t.Fatal("repeat")
			}
			if !same {
				continue
			}
			manual.Fact.Confidence = "confirmed"
			if r := preview(manual); len(r.Pairs) != 1 || !r.Pairs[0].CanLink {
				t.Fatal("changed confidence", r.Pairs)
			}
			actual.Fact.Yen = yen(-25)
			if r := preview(actual); r.ID != "" || len(r.Pairs) != 1 || r.Pairs[0].CanLink {
				t.Fatal("correction", r.Pairs)
			}
			d.Choice = "distinct"
			save(preview(actual, d))
			if len(b.Snapshot().linked) != 0 {
				t.Fatal("link survived")
			}
		}
	}
}

func TestManualDebitBoundaries(t *testing.T) {
	a := Fact{ID: "csv/first", Category: "振替", Date: "2032-04-10", Yen: yen(-24), Confidence: "confirmed"}
	b := Fact{ID: "manual/one", Category: "固定費", Date: a.Date, Yen: a.Yen, Confidence: "confirmed"}
	s := Snapshot{Facts: []Fact{a, b}}
	if p, e := s.reconcile(nil); e != nil || len(p) > 0 {
		t.Fatal("unrelated update", p, e)
	}
	d := Decision{CSV: a.ID, Scheduled: b.ID, Choice: "same"}
	if p, e := s.reconcileRows([]Decision{d}, map[string]bool{b.ID: true}); e != nil || len(p) > 0 {
		t.Fatal(p, e)
	}
	c := a
	c.ID = "csv/other"
	s.Facts = append(s.Facts, c)
	if p, e := s.reconcileRows(nil, map[string]bool{c.ID: true}); e != nil || len(p) != 1 || p[0].CanLink {
		t.Fatal("double assignment", p, e)
	}
	c.Confidence = "estimated"
	if debitMatch(c, b) || debitMatch(a, a) {
		t.Fatal("unconfirmed or CSV pair")
	}
	b.Date = "2032-04-11"
	if debitMatch(a, b) {
		t.Fatal("date mismatch")
	}
}

func TestManualDebitIncludedInBalance(t *testing.T) {
	for _, included := range []bool{false, true} {
		manual := Fact{ID: "manual/one", Category: "固定費", Date: "2032-04-01", Yen: yen(-24), Confidence: "confirmed"}
		actual := Fact{ID: "csv/one", Category: "振替", Date: manual.Date, Yen: manual.Yen, Confidence: "confirmed"}
		s := Snapshot{Version: "v", Opening: 100, Start: manual.Date, End: "2032-04-30", Anchor: 15, AsOf: "2032-04-01T09:00:00+09:00", BalanceSource: "test", Facts: []Fact{manual}, Evidence: map[string]Evidence{manual.ID: {Source: "test", Included: included}}}
		choice := "included"
		if included {
			choice = "pending"
		}
		in := Intake{Version: "v", Rows: []Candidate{{Fact: actual, Select: true, BasisChoice: choice, Evidence: Evidence{Source: "bank/test", Included: !included}}}, Decisions: []Decision{{CSV: actual.ID, Scheduled: manual.ID, Choice: "same"}}}
		r, updated, _, err := s.inspect(in)
		if err != nil || !updated.Evidence[actual.ID].Included || r.After.Forecast.Days[0].Closing != 100 {
			t.Fatal("already reflected", err, updated.Evidence)
		}
	}
}

func TestReceiptReferenceReservesBothSides(t *testing.T) {
	line := func(id string) Fact {
		return Fact{ID: id, Date: "2032-02-15", Yen: yen(-12), Confidence: "confirmed", Category: "food"}
	}
	a, b, x, y := line("csv/a"), line("csv/b"), line("purchase/x"), line("purchase/y")
	for _, rows := range [][]Fact{{a, b, x, y}, {y, x, b, a}} {
		s := Snapshot{Facts: rows, Food: Pantry{Refs: map[string]string{x.ID: a.ID}}}
		pairs, err := s.reconcile(nil)
		if err != nil || len(pairs) != 3 || s.linked[x.ID] != a.ID {
			t.Fatal(pairs, err)
		}
		var choices []Decision
		for _, p := range pairs {
			free := p.CSV.ID == b.ID && p.Scheduled.ID == y.ID
			if p.CanLink != free {
				t.Fatal(p)
			}
			choice := "distinct"
			if free {
				choice = "same"
			}
			choices = append(choices, Decision{CSV: p.CSV.ID, Scheduled: p.Scheduled.ID, Choice: choice})
		}
		if left, err := s.reconcile(choices); err != nil || len(left) != 0 || s.linked[x.ID] != a.ID || s.linked[y.ID] != b.ID {
			t.Fatal(left, s.linked, err)
		}
	}
}
