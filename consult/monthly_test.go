package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const historyHeader = "kind,source,id,date,merchant,amount\n"
const monthlyHistory = historyHeader + `card,A,a,2031-12-14,media,7
card,A,b,2032-01-14,media,7
bank,B,c,2031-12-13,rent,59
bank,B,d,2032-01-13,rent,60
wallet,A,a,2031-12-16,media,7
wallet,A,b,2032-01-16,media,7
`

func TestMonthlyIsolation(t *testing.T) {
	s := fixture()
	in := MonthlyInput{s.Version, monthlyHistory + `bank,B,d,2032-01-13,rent,60
bank,B,e,2032-02-13,rent,61
card,A,f,2031-12-18,media,19
card,A,g,2032-01-18,media,19
card,B,x,2031-12-18,media,19
card,B,y,2032-01-29,media,19
card,C,z,2031-12-18,media,7
card,D,z,2032-01-18,media,7
card,E,x,2031-07-18,archive,9
card,E,y,2031-08-18,archive,9`}
	r, e := s.Monthly(in)
	if e != nil || r.Ignored != 2 || len(r.Candidates) != 4 {
		t.Fatal(r, e)
	}
	seen := map[string]bool{}
	for _, c := range r.Candidates {
		if len(c.History) != 2 || seen[c.Key] || c.Previous != "" {
			t.Fatal(c)
		}
		seen[c.Key] = true
		if c.Kind == "bank" && (len(c.Matches) != 1 || c.History[1].Amount != 60) {
			t.Fatal("variable amount or match")
		}
		if c.Kind == "card" && c.History[0].Amount != c.History[1].Amount {
			t.Fatal("combined charges")
		}
	}
	for _, bad := range []string{monthlyHistory + "card,A,a,2031-12-14,media,9", historyHeader + "card_payment,B,e,2031-12-16,media,20", historyHeader + "card,B,e,2031-13-01,media,10", historyHeader + "wallet,A,e,2031-12-12,media,-1", "wrong"} {
		if _, err := s.Monthly(MonthlyInput{s.Version, bad}); err == nil {
			t.Fatal("bad CSV")
		}
	}
}
func TestMonthlyApprovedOnly(t *testing.T) {
	p, q := privateDir(t), privateDir(t)
	b := openTest(t, p, q)
	before := b.Snapshot()
	in := MonthlyInput{before.Version, monthlyHistory}
	result, e := before.Monthly(in)
	if e != nil || len(result.Candidates) != 3 {
		t.Fatal(e)
	}
	bank, card, wallet := result.Candidates[0], result.Candidates[1], result.Candidates[2]
	cardChoice := MonthlyChoice{Key: card.Key, Choice: "continue", Category: "movie", Amount: 8, First: card.First, PaymentDay: 15}
	once := MonthlyChoice{Key: bank.Key, Choice: "once"}
	cancelled := MonthlyChoice{Key: wallet.Key, Choice: "cancelled"}
	for _, choices := range [][]MonthlyChoice{{}, {once, once}, {{Key: bank.Key, Choice: "continue", Category: "rent", Amount: 60, First: bank.First}}, {{Key: card.Key, Choice: "continue", Category: "movie", First: card.First, Amount: 8}}, {{Key: card.Key, Choice: "once", Amount: 8}}, {{Key: "missing", Choice: "cancelled"}}} {
		if _, e := b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: choices}); !errors.Is(e, ErrSchedule) {
			t.Fatal("invalid choice", choices, e)
		}
	}
	rev, e := b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{once, cancelled}})
	if e != nil || rev.ID == "" || !reflect.DeepEqual(rev.Before, rev.After) || !reflect.DeepEqual(b.Snapshot(), before) {
		t.Fatal("unexpected change", e)
	}
	b.Discard(rev.ID)
	req := MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{once, cardChoice, cancelled}}
	rev, e = b.ReviewMonthly(req)
	if e != nil || rev.ID == "" || len(rev.Schedule.Lines) != 1 || rev.Schedule.Lines[0].Payment != "2032-02-15" || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("review", e)
	}
	if rev.After.Forecast.Days[2].Closing != rev.Before.Forecast.Days[2].Closing-8 || rev.After.Forecast.Days[1].Closing != rev.Before.Forecast.Days[1].Closing {
		t.Fatal("payment date")
	}
	token := ConfirmImport{rev.ID, rev.Version, "monthly"}
	if _, e := b.Import(token); e != nil {
		t.Fatal(e)
	}
	if _, e := b.ReviewMonthly(req); !errors.Is(e, ErrStale) {
		t.Fatal("stale")
	}
	b = openTest(t, p, q)
	if _, e := b.Import(token); e != nil {
		t.Fatal("restore", e)
	}
	s := b.Snapshot()
	if len(s.Schedule.Rules) != 1 || len(s.Schedule.Monthly) != 3 || len(s.Facts) != len(before.Facts)+1 {
		t.Fatal("unexpected entries")
	}
	req.Version = s.Version
	again, e := s.Monthly(req.MonthlyInput)
	if e != nil || again.Candidates[1].Previous != "continue" || len(again.Candidates[1].Matches) == 0 {
		t.Fatal("missing history")
	}
	if _, e := b.ReviewMonthly(req); !errors.Is(e, ErrSchedule) {
		t.Fatal("repeat")
	}
}
func TestMonthlyFromBank(t *testing.T) {
	s := fixture()
	s.Evidence = map[string]Evidence{}
	for _, kind := range []string{"bank", "card_payment"} {
		for _, day := range []string{"2031-12-13", "2032-01-13"} {
			key := sourceID(kind, "source", day)
			s.Evidence[key] = Evidence{Source: kind + "/source", Included: true}
			s.Facts = append(s.Facts, Fact{ID: key, Category: "merchant", Date: day, Yen: yen(-7), Confidence: "confirmed"})
		}
	}
	r, e := s.Monthly(MonthlyInput{Version: s.Version, CSV: historyHeader + "bank,source,2032-01-13,2032-01-13,merchant,7"})
	if e != nil || len(r.Candidates) != 1 || r.Ignored != 1 || r.Inspected != 2 || r.Candidates[0].Kind != "bank" {
		t.Fatal(r, e)
	}
	v, e := s.Monthly(MonthlyInput{Version: s.Version, CSV: strings.ReplaceAll(monthlyHistory, "media", "other")})
	if e != nil || len(v.Candidates) != 4 {
		t.Fatal(e)
	}
}

func TestMonthlyEndAndAmbiguous(t *testing.T) {
	s := fixture()
	s.Start = "2032-03-15"
	s.End = "2032-05-14"
	in := MonthlyInput{s.Version, historyHeader + "card,X,a,2032-01-31,monthly,10\ncard,X,b,2032-02-29,monthly,10\n"}
	result, e := s.Monthly(in)
	if e != nil || len(result.Candidates) != 1 || result.Candidates[0].First != "2032-03-31" {
		t.Fatal("month end")
	}
	in.CSV += "card,X,c,2032-01-29,monthly,10"
	result, e = s.Monthly(in)
	if e != nil || len(result.Candidates) != 0 {
		t.Fatal("ambiguous charges")
	}
}

func TestMonthlyAmbiguousEvidence(t *testing.T) {
	s := fixture()
	s.Schedule.Rules = []Series{{ID: "existing", Category: "other", Card: "A", Yen: -7, First: "2032-02-14", Every: 1, PaymentDay: 15}}
	in := MonthlyInput{s.Version, monthlyHistory + `card,A,c,2032-01-14,media,7
card,A,c,2032-01-14,media,7
card,A,d,2031-12-13,media,11
card,A,e,2032-01-13,media,11
card,B,a,2031-12-01,media,7
card,B,b,2032-01-25,media,7
card,B,c,2032-01-26,media,7
card,C,a,2031-06-01,media,7
card,C,b,2031-07-01,media,7
card,C,c,2031-07-01,media,7`}
	r, e := s.Monthly(in)
	if e != nil || len(r.NeedsReview) != 1 || len(r.Candidates) != 3 || r.Ignored != 1 {
		t.Fatal(e, r)
	}
	c := r.NeedsReview[0]
	if c.First != "" || c.Source != "A" || c.Kind != "card" || len(c.History) != 3 || len(c.Matches) != 1 || !reflect.DeepEqual(c.History[1], c.History[2]) {
		t.Fatal(c)
	}
	for _, other := range r.Candidates {
		if other.Key == c.Key {
			t.Fatal("ambiguous candidate selectable")
		}
	}
	s.Schedule.Monthly = map[string]string{c.Key: "cancelled"}
	again, e := s.Monthly(in)
	if e != nil || again.NeedsReview[0].Previous != "cancelled" {
		t.Fatal(e)
	}
}
func TestMonthlyAmbiguousCannotSave(t *testing.T) {
	b, e := NewBook(fixture())
	if e != nil {
		t.Fatal(e)
	}
	s := b.Snapshot()
	in := MonthlyInput{s.Version, historyHeader + "card,A,a,2031-12-14,media,7\ncard,A,b,2032-01-14,media,7\ncard,A,c,2032-01-15,media,7"}
	r, e := s.Monthly(in)
	if e != nil || len(r.NeedsReview) != 1 || len(r.Candidates) != 0 {
		t.Fatal(e, r)
	}
	key := r.NeedsReview[0].Key
	for _, d := range []MonthlyChoice{{Key: key, Choice: "once"}, {Key: key, Choice: "cancelled"}, {Key: key, Choice: "continue", Amount: 7, Category: "media", First: "2032-02-14", PaymentDay: 15, Distinct: true}} {
		if _, e = b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{d}}); !errors.Is(e, ErrSchedule) {
			t.Fatal(e)
		}
	}
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("changed snapshot")
	}
}

func TestMonthlyBundle(t *testing.T) {
	p, q := privateDir(t), privateDir(t)
	b := openTest(t, p, q)
	in := MonthlyInput{b.Snapshot().Version, mediaSeries}
	result, err := b.Snapshot().Monthly(in)
	if err != nil {
		t.Fatal(err)
	}
	c := result.Candidates[0]
	d := MonthlyChoice{Key: c.Key, Choice: "continue", Category: c.Merchant, Amount: 7, First: c.First, PaymentDay: 15, Distinct: true}
	review := func() (ScheduleReview, error) {
		return b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{d}})
	}
	for _, parts := range [][]MonthlyPart{
		{{Category: "A", Amount: 7}}, {{Category: "A", Amount: 5}, {Category: "B", Amount: 1}}, {{Category: "A", Amount: 5}, {Category: "B", Amount: 3}}, {{Category: "A", Amount: 5}, {Category: " a ", Amount: 2}}, {{Category: "A", Amount: 7}, {Category: "B", Amount: 0}}, {{Category: "", Amount: 5}, {Category: "B", Amount: 2}},
	} {
		d.Parts = parts
		if _, err := review(); !errors.Is(err, ErrSchedule) {
			t.Fatal(parts, err)
		}
	}
	d.Parts = []MonthlyPart{{Category: "A", Amount: 5}, {Category: "B", Amount: 2}}
	d.Distinct = false
	rev, err := review()
	if err != nil || len(rev.Schedule.Lines) != 2 || rev.After.Forecast.Days[2].Closing != rev.Before.Forecast.Days[2].Closing-7 {
		t.Fatal("bundle", err)
	}
	if _, err = b.Import(ConfirmImport{rev.ID, rev.Version, "bundle"}); err != nil {
		t.Fatal(err)
	}
	b = openTest(t, p, q)
	s := b.Snapshot()
	in.Version = s.Version
	if _, err = review(); !errors.Is(err, ErrSchedule) {
		t.Fatal("replay")
	}
	again, err := s.Monthly(in)
	if err != nil || len(again.Candidates[0].Matches) != 2 || len(s.Schedule.Rules) != 2 {
		t.Fatal("links", err)
	}
	// 初回利用後に片方を終了。翌月の引落は両方、翌々月は継続分だけ。
	rules := s.Schedule.Rules
	rules[0].Last = rules[0].First
	for i := range rules {
		rules[i].MonthsLater = 1
	}
	bill := Bill{Card: "A", Payment: "2032-03-15", Amount: 7, Included: map[string]int64{}}
	build := func() Schedule {
		out, e := BuildSchedule("2032-02-13", "2032-03-31", rules, []Bill{bill})
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	due := build()
	if len(due.Lines) != 3 {
		t.Fatal(due.Lines)
	}
	for _, l := range due.Lines {
		if l.Payment == "2032-03-15" {
			if !l.Review {
				t.Fatal("unknown inclusion")
			}
			bill.Included[l.Key] = -l.Yen
		}
	}
	paid := build()
	if len(paid.Rows) != 2 || *paid.Rows[0].Fact.Yen != -7 || *paid.Rows[1].Fact.Yen != -2 || paid.Rows[1].Fact.Date != "2032-04-15" {
		t.Fatal(paid)
	}
}
