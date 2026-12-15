package consult

import (
	"errors"
	"reflect"
	"testing"
)

func mixedCardBook(t *testing.T) *Book {
	t.Helper()
	s := Snapshot{Version: "v", Start: "2032-01-15", End: "2032-04-14", Anchor: 15, Opening: 24,
		Budgets: []Budget{{ID: "home", Category: "日用品", Start: "2032-01-15", End: "2032-02-14", Mode: "dated", Payment: "2032-01-16", Limit: 10}}}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	p := Purchase{"soap", "home", "2032-01-16", "card", "purchase/soap", "石けん", 8}
	d, e := b.ReviewFacts(Intake{Version: "v", Purchase: &PurchaseChange{Purchase: p, PaymentDate: "2032-02-18"}})
	if e != nil {
		t.Fatal(e)
	}
	saved, e := b.Import(ConfirmImport{d.ID, d.Version, "buy"})
	if e != nil {
		t.Fatal(e)
	}
	rules := []Series{
		{ID: "pass", Category: "定期券", First: "2032-01-15", Last: "2032-01-15", Every: 3, Card: "A", MonthsLater: 1, PaymentDay: 18, Yen: -20},
		{ID: "video", Category: "動画", First: "2032-01-16", Last: "2032-02-16", Every: 1, Card: "A", MonthsLater: 1, PaymentDay: 18, Yen: -4},
		{ID: "music", Category: "音楽", First: "2032-01-17", Last: "2032-02-17", Every: 1, Card: "A", MonthsLater: 1, PaymentDay: 18, Yen: -5}}
	bills := []Bill{
		{Card: "A", Payment: "2032-02-18", Amount: 26, Included: map[string]int64{"pass/2032-01": 9, "video/2032-01": 4, "music/2032-01": 5}},
		{Card: "A", Payment: "2032-03-18", Amount: 20, Included: map[string]int64{"pass/2032-01": 11, "video/2032-02": 4, "music/2032-02": 5}}}
	r, e := b.ReviewSchedule(ScheduleInput{Version: saved.Version, Rules: rules, Bills: bills, Assignments: []Assignment{{p.ID, "bill/A/2032-02"}}})
	if e != nil || r.ID == "" {
		t.Fatal(e)
	}
	for _, l := range r.Schedule.Lines {
		if l.Remaining != 0 || l.Review {
			t.Fatal(l)
		}
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "bills"}); e != nil {
		t.Fatal(e)
	}
	return b
}

func TestPostponeMixedBills(t *testing.T) {
	b := mixedCardBook(t)
	s := b.Snapshot()
	q := ScheduleInput{Version: s.Version, Postpone: &Postpone{"soap", "bill/A/2032-02", "bill/A/2032-03", yen(2)}}
	r, e := b.ReviewSchedule(q)
	if e != nil || r.ID == "" || r.Postponed == nil || len(r.BillDifferences) != 2 || r.BillDifferences[0].Delta != -8 || r.BillDifferences[1].Delta != 10 {
		t.Fatal(e, r.BillDifferences)
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("破棄後に変更")
	}
	r, e = b.ReviewSchedule(q)
	if e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, "move"}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = b.ReviewSchedule(q); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	after := b.Snapshot()
	if !reflect.DeepEqual(s.Budgets, after.Budgets) || !reflect.DeepEqual(s.Schedule.Rules, after.Schedule.Rules) || len(after.Facts) != 2 {
		t.Fatal("予算・定期支出・出金件数")
	}
	for i, bill := range after.Schedule.Bills {
		if !reflect.DeepEqual(bill.Included, s.Schedule.Bills[i].Included) {
			t.Fatal("請求内訳")
		}
	}
	for i, state := range []Snapshot{s, after} {
		ledger, e := state.Ledger()
		if e != nil || ledger.Budgets[0].Spent != 8 || ledger.Periods[0].Purchases != 8 || ledger.Periods[0].Cards.Later != 8 || ledger.Periods[1+i].Cards.Earlier != 8 || ledger.Periods[2-i].Cards != nil {
			t.Fatal(e, ledger.Periods)
		}
		c, e := state.Cashflow()
		if e != nil {
			t.Fatal(e)
		}
		net := int64(24)
		for j, d := range c.Required.Days {
			if d.Date == "2032-02-18" {
				net -= []int64{26, 18}[i]
			}
			if d.Date == "2032-03-18" {
				net -= []int64{20, 30}[i]
			}
			planned := net
			if d.Date >= "2032-01-16" {
				planned -= 2
			}
			if d.Closing != net || c.Planned.Days[j].Closing != planned {
				t.Fatal(i, d, c.Planned.Days[j])
			}
		}
		f, e := state.Funding(FundingRequest{Version: state.Version})
		if e != nil || f.Current.Total != []int64{24, 26}[i] || f.Current.Deadlines[0].Date != []string{"2032-02-18", "2032-03-18"}[i] {
			t.Fatal(e, f.Current)
		}
	}
}

func TestPostponeGuards(t *testing.T) {
	b := mixedCardBook(t)
	initial := b.Snapshot()
	q := Postpone{"soap", "bill/A/2032-02", "bill/A/2032-03", yen(0)}
	for _, change := range []func(*Postpone){
		func(m *Postpone) { m.To = m.From }, func(m *Postpone) { m.From, m.To = m.To, m.From },
		func(m *Postpone) { m.Fee = nil }, func(m *Postpone) { m.Fee = yen(-1) }, func(m *Postpone) { m.Fee = yen(999999999) },
		func(m *Postpone) { m.PurchaseID = "missing" }, func(m *Postpone) { m.To = "bill/A/2032-04" },
	} {
		bad := q
		change(&bad)
		if _, e := b.ReviewSchedule(ScheduleInput{Version: initial.Version, Postpone: &bad}); !errors.Is(e, ErrSchedule) {
			t.Fatal(bad, e)
		}
	}
	for _, id := range []string{q.From, q.To} {
		for _, change := range []func(*Snapshot){
			func(s *Snapshot) { s.Evidence[id] = Evidence{Included: true} },
			func(s *Snapshot) { s.linked = map[string]string{id: "csv/bank"} },
			func(s *Snapshot) {
				for i, b := range s.Schedule.Bills {
					if billKey(b) == id {
						s.Schedule.Bills[i].Confirmed = true
					}
				}
			},
		} {
			s := clone(initial)
			change(&s)
			if _, _, e := s.postpone(q); !errors.Is(e, ErrSchedule) {
				t.Fatal(id, e)
			}
		}
	}
	if _, e := b.ReviewSchedule(ScheduleInput{Version: initial.Version, Postpone: &q, Bills: initial.Schedule.Bills}); !errors.Is(e, ErrSchedule) {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(initial, b.Snapshot()) {
		t.Fatal("拒否後に変更")
	}
}

func TestPostponeBankMatch(t *testing.T) {
	b := mixedCardBook(t)
	csv := Candidate{Fact: Fact{"csv/test", "口座引落", "2032-03-18", yen(-30), "confirmed"}, Select: true, Evidence: Evidence{Source: "銀行"}}
	r, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Rows: []Candidate{csv}})
	if e != nil {
		t.Fatal(e)
	}
	saved, e := b.Import(ConfirmImport{r.ID, r.Version, "statement"})
	if e != nil {
		t.Fatal(e)
	}
	q := ScheduleInput{Version: saved.Version, Postpone: &Postpone{"soap", "bill/A/2032-02", "bill/A/2032-03", yen(2)}}
	d, e := b.ReviewSchedule(q)
	if e != nil || d.ID != "" || len(d.Pairs) != 1 || !d.Pairs[0].CanLink {
		t.Fatal(e, d.Pairs)
	}
	q.Decisions = []Decision{{csv.Fact.ID, q.Postpone.To, "same"}}
	d, e = b.ReviewSchedule(q)
	if e != nil || d.ID == "" {
		t.Fatal(e, d.Pairs)
	}
	if _, e = b.Import(ConfirmImport{d.ID, d.Version, "match"}); e != nil {
		t.Fatal(e)
	}
	after := b.Snapshot()
	c, e := after.Cashflow()
	if e != nil || c.Required.Days[len(c.Required.Days)-1].Closing != -24 || after.linked[q.Postpone.To] != csv.Fact.ID {
		t.Fatal(e, after.linked)
	}
	for _, k := range after.movableBills() {
		if k == q.Postpone.To {
			t.Fatal("照合済み請求")
		}
	}
}

func TestPostponeFeeRecovery(t *testing.T) {
	initial := mixedCardBook(t).Snapshot()
	primary, backup := privateDir(t), privateDir(t)
	b, e := OpenLocalBook(primary, backup, initial)
	if e != nil {
		t.Fatal(e)
	}
	q := ScheduleInput{Version: initial.Version, Postpone: &Postpone{"soap", "bill/A/2032-02", "bill/A/2032-03", yen(2)}}
	r, e := b.ReviewSchedule(q)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "postpone"}); e != nil {
		t.Fatal(e)
	}
	restored, e := OpenLocalBook(primary, backup, initial)
	if e != nil {
		t.Fatal(e)
	}
	s := restored.Snapshot()
	query := Query{Category: "A", Start: "2032-03-01", End: "2032-03-31"}
	v, e := s.invoiceSummaries(query)
	if e != nil || len(v) != 1 || v[0].PostponementFee != 2 || v[0].Assigned != 30 || v[0].Unassigned != 0 || v[0].Purchases != 8 {
		t.Fatal(e, v)
	}
	bill := s.Schedule.Bills[1]
	bill.Confirmed = true
	change, e := restored.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{bill}})
	if e != nil || len(change.BillDifferences) != 1 || change.BillDifferences[0].ReleasedFee != 2 {
		t.Fatal(e, change.BillDifferences)
	}
	if _, e = restored.Import(ConfirmImport{change.ID, change.Version, "final"}); e != nil {
		t.Fatal(e)
	}
	v, e = restored.Snapshot().invoiceSummaries(query)
	if e != nil || len(v) != 1 || v[0].Total != 30 || v[0].PostponementFee != 0 || v[0].Unassigned != 2 {
		t.Fatal(e, v)
	}
}
