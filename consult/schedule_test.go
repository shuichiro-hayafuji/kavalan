package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestSeriesDates(t *testing.T) {
	loan := Series{ID: "repay", Category: "返済", First: "2031-12-31", Every: 1, Yen: -7, ByMonth: map[time.Month]int64{1: -48, 7: -48}, Exceptions: map[string]Adjustment{"2032-03": {Skip: true}, "2032-04": {Yen: yen(-19)}}}
	plan, err := BuildSchedule("2032-01-01", "2032-07-31", []Series{loan}, nil)
	if err != nil || len(plan.Lines) != 6 {
		t.Fatal(plan, err)
	}
	for i, date := range []string{"2032-01-31", "2032-02-29", "2032-04-30", "2032-05-31", "2032-06-30", "2032-07-31"} {
		line := plan.Lines[i]
		if line.Use != date || line.Payment != date || line.Yen != []int64{-48, -7, -19, -7, -7, -48}[i] {
			t.Fatal(line)
		}
	}
}

func TestPassAndCancellation(t *testing.T) {
	pass := Series{ID: "pass", Category: "定期券", Card: "A", First: "2031-12-02", Last: "2032-03-02", Every: 3, Yen: -600, MonthsLater: 1, PaymentDay: 10}
	plan, err := BuildSchedule("2032-01-01", "2032-07-31", []Series{pass}, nil)
	if err != nil || len(plan.Lines) != 2 || plan.Lines[0].Payment != "2032-01-10" || plan.Lines[1].Payment != "2032-04-10" {
		t.Fatal(plan, err)
	}
	pass.Exceptions = map[string]Adjustment{"2031-12": {Payment: "2032-05-12"}}
	plan, err = BuildSchedule("2032-04-01", "2032-08-31", []Series{pass}, nil)
	if err != nil || len(plan.Lines) != 2 || plan.Lines[0].Payment != "2032-05-12" {
		t.Fatal(plan, err)
	}
}

func cardSeries(id string) Series {
	return Series{ID: id, Category: id, First: "2032-02-01", Last: "2032-02-01", Every: 1, Card: "A", PaymentDay: 15, Yen: -20}
}
func TestBillPartialAndUnknown(t *testing.T) {
	rules := []Series{cardSeries("one"), cardSeries("two"), cardSeries("three")}
	bill := Bill{Card: "A", Payment: "2032-02-15", Amount: 40, Included: map[string]int64{"one/2032-02": 20, "two/2032-02": 5}}
	p, err := BuildSchedule("2032-02-01", "2032-02-28", rules, []Bill{bill})
	if err != nil || len(p.Rows) != 3 || p.Lines[0].Remaining != 0 || p.Lines[1].Remaining != -15 || !p.Lines[2].Review || p.Rows[2].Fact.Confidence != "unknown" {
		t.Fatal(p, err)
	}
	bill.Included["three/2032-02"] = 0
	p, err = BuildSchedule("2032-02-01", "2032-02-28", rules, []Bill{bill})
	if err != nil || p.Lines[2].Review || p.Lines[2].Remaining != -20 {
		t.Fatal(p, err)
	}
	for _, n := range []int64{-1, 21, 90} {
		bill.Included["two/2032-02"] = n
		if _, err := BuildSchedule("2032-02-01", "2032-02-28", rules, []Bill{bill}); !errors.Is(err, ErrSchedule) {
			t.Fatal(n, err)
		}
	}
}

func TestScheduleReviewAndConfirm(t *testing.T) {
	s := Snapshot{Version: "v1", Start: "2032-02-01", End: "2032-03-31", Opening: 100, Anchor: 1}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	commit := func(in ScheduleInput, id string, changes int, want int64) string {
		t.Helper()
		data, _ := json.Marshal(in)
		w := request(h, "facts/schedule", string(data))
		var r ScheduleReview
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.ID == "" || len(r.Changes) != changes || r.After.Forecast.Days[59].Closing != want {
			t.Fatal(w.Code, r.Changes, r.ID)
		}
		if b.Snapshot().Version != in.Version {
			t.Fatal("確認前の変更")
		}
		result, e := b.Import(ConfirmImport{r.ID, r.Version, id})
		if e != nil || !reflect.DeepEqual(result.Current, r.After) {
			t.Fatal(e)
		}
		return result.Version
	}
	rule := cardSeries("music")
	v := commit(ScheduleInput{Version: "v1", Rules: []Series{rule}}, "one", 1, 80)
	bill := Bill{Card: "A", Payment: "2032-02-15", Amount: 30, Confirmed: true, Included: map[string]int64{"music/2032-02": 20}}
	v = commit(ScheduleInput{Version: v, Bills: []Bill{bill}}, "two", 2, 70)
	stored := b.Snapshot()
	stored.Schedule.Bills[0].Included["music/2032-02"] = 5
	if len(stored.Facts) != 1 || b.Snapshot().Schedule.Bills[0].Included["music/2032-02"] != 20 {
		t.Fatal(stored)
	}
	repeat, e := b.ReviewSchedule(ScheduleInput{Version: v, Bills: []Bill{bill}})
	if e != nil || repeat.ID != "" {
		t.Fatal(repeat, e)
	}
	bill.Amount = 25
	march := Bill{Card: "A", Payment: "2032-03-15", Amount: 15}
	v = commit(ScheduleInput{Version: v, Bills: []Bill{bill, march}}, "three", 2, 60)
	if _, e = b.ReviewSchedule(ScheduleInput{Version: v, Bills: []Bill{bill, bill}}); !errors.Is(e, ErrSchedule) {
		t.Fatal(e)
	}
}

func TestCancelFutureOnly(t *testing.T) {
	s := Snapshot{Version: "v1", Start: "2032-02-01", End: "2032-05-31", Opening: 100, Anchor: 1}
	b, _ := NewBook(s)
	rule := cardSeries("channel")
	rule.Last = ""
	rule.MonthsLater = 1
	r, e := b.ReviewSchedule(ScheduleInput{Version: "v1", Rules: []Series{rule}})
	if e != nil || len(r.Changes) != 4 {
		t.Fatal(e)
	}
	done, e := b.Import(ConfirmImport{r.ID, r.Version, "add"})
	if e != nil {
		t.Fatal(e)
	}
	rule.Last = "2032-03-01"
	after, e := b.ReviewSchedule(ScheduleInput{Version: done.Version, Rules: []Series{rule}})
	if e != nil || len(after.Changes) != 2 || after.After.Forecast.Days[119].Closing != 60 {
		t.Fatal(after.Changes, e)
	}
}

func TestBillDifferenceAndReservedIDs(t *testing.T) {
	s := Snapshot{Version: "first", Start: "2032-02-01", End: "2032-03-31", Opening: 100, Anchor: 1}
	b, _ := NewBook(s)
	bill := Bill{Card: "A", Payment: "2032-02-15", Amount: 40}
	r, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{bill}})
	if e != nil || len(r.BillDifferences) != 1 || r.BillDifferences[0].Delta != 40 {
		t.Fatal(r.BillDifferences, e)
	}
	a, e := b.Import(ConfirmImport{r.ID, s.Version, "bill"})
	if e != nil {
		t.Fatal(e)
	}
	bill.Amount = 30
	bill.Payment = "2032-02-20"
	other := Bill{Card: "B", Payment: "2032-02-15", Amount: 15}
	r, e = b.ReviewSchedule(ScheduleInput{Version: a.Version, Bills: []Bill{bill, other}})
	if e != nil || len(r.BillDifferences) != 2 || r.BillDifferences[0].Delta != -10 || r.BillDifferences[0].Before.Payment != "2032-02-15" || r.BillDifferences[1].Card != "B" {
		t.Fatal(r.BillDifferences, e)
	}
	_, e = b.ReviewFacts(Intake{Version: a.Version, Rows: []Candidate{{Fact: b.Snapshot().Facts[0], Select: true}}})
	if !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
}

func TestCorrectInvoiceFromCashflow(t *testing.T) {
	b, err := NewBook(Snapshot{Version: "v1", Start: "2032-02-01", End: "2032-03-31", Opening: 100, Anchor: 1})
	if err != nil {
		t.Fatal(err)
	}
	bill := Bill{Card: "A", Payment: "2032-02-15", Amount: 30}
	seed, err := b.ReviewSchedule(ScheduleInput{Version: "v1", Rules: []Series{cardSeries("monthly")}, Bills: []Bill{bill, {Card: "A", Payment: "2032-03-15", Amount: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{seed.ID, seed.Version, "seed"}); err != nil {
		t.Fatal(err)
	}
	view, err := b.Snapshot().Cashflow()
	if err != nil || view.Required.Days[59].Closing != 60 || view.Entries[0].Invoice.Items[0].Reason == "" {
		t.Fatal(err, view.Entries)
	}
	bill.Included = map[string]int64{"monthly/2032-02": 0}
	input := ScheduleInput{Version: view.Version, Bills: []Bill{bill}}
	preview, err := b.ReviewSchedule(input)
	if err != nil || preview.After.Forecast.Days[59].Closing != 40 || b.Snapshot().Version != view.Version {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{preview.ID, preview.Version, "correct"}); err != nil {
		t.Fatal(err)
	}
	after, err := b.Snapshot().Cashflow()
	if err != nil || after.Required.Days[59].Closing != 40 || after.Entries[0].Invoice.Items[0].Reason != "" || !reflect.DeepEqual(after.Entries[1], view.Entries[1]) {
		t.Fatal(err, after.Entries)
	}
	if _, err = b.ReviewSchedule(input); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}

func TestMultiMonthBillRevision(t *testing.T) {
	s := Snapshot{Version: "first", Start: "2032-02-01", End: "2032-03-31", Opening: 100, Anchor: 15}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	key := "pass/2032-02"
	feb := Bill{Card: "A", Payment: "2032-02-15", Amount: 40, Included: map[string]int64{key: 20}}
	mar := Bill{Card: "A", Payment: "2032-03-15", Amount: 10}
	other := Bill{Card: "B", Payment: "2032-02-15", Amount: 5}
	initial, err := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: []Series{cardSeries("pass")}, Bills: []Bill{mar, feb, other}})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := b.Import(ConfirmImport{initial.ID, s.Version, "initial"})
	if err != nil {
		t.Fatal(err)
	}
	before := b.Snapshot()
	feb.Amount = 25
	feb.Payment = "2032-02-18"
	feb.Confirmed = true
	feb.Included = map[string]int64{key: 12}
	mar.Amount = 22
	mar.Included = map[string]int64{key: 8}
	other.Amount = 6
	input := ScheduleInput{Version: saved.Version, Bills: []Bill{other, mar, feb}}
	for _, bad := range [][]Bill{{other, mar, mar}, {other, mar, {Card: "A", Payment: feb.Payment, Amount: 25, Included: map[string]int64{key: 13}}}} {
		if _, e := b.ReviewSchedule(ScheduleInput{Version: saved.Version, Bills: bad}); !errors.Is(e, ErrSchedule) || !reflect.DeepEqual(b.Snapshot(), before) {
			t.Fatal(e)
		}
	}
	r, err := b.ReviewSchedule(input)
	if err != nil || r.ID == "" || len(r.BillDifferences) != 3 || r.Schedule.Lines[0].Remaining != 0 || !reflect.DeepEqual(b.Snapshot(), before) {
		t.Fatal(err, r.BillDifferences)
	}
	want := []BundlePayment{{Payment: feb.Payment, Amount: 12, Confirmed: true}, {Payment: mar.Payment, Amount: 8, Confirmed: false}}
	if !reflect.DeepEqual(r.InvoicePayments[key], want) {
		t.Fatal(r.InvoicePayments)
	}
	deltas := map[string]int64{}
	for _, d := range r.BillDifferences {
		deltas[d.Card+d.Month] = d.Delta
	}
	if !reflect.DeepEqual(deltas, map[string]int64{"A2032-02": -15, "A2032-03": 12, "B2032-02": 1}) {
		t.Fatal(deltas)
	}
	for _, d := range r.After.Forecast.Days {
		expected := int64(100)
		if d.Date >= other.Payment {
			expected -= 6
		}
		if d.Date >= feb.Payment {
			expected -= 25
		}
		if d.Date >= mar.Payment {
			expected -= 22
		}
		if d.Closing != expected {
			t.Fatal(d.Date, d.Closing, expected)
		}
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(b.Snapshot(), before) {
		t.Fatal("破棄後に変更")
	}
	r, err = b.ReviewSchedule(input)
	if err != nil {
		t.Fatal(err)
	}
	token := ConfirmImport{r.ID, saved.Version, "batch"}
	applied, err := b.Import(token)
	if err != nil || !reflect.DeepEqual(applied.Current.Forecast.Days, r.After.Forecast.Days) {
		t.Fatal(err)
	}
	if again, e := b.Import(token); e != nil || again.Version != applied.Version {
		t.Fatal(e)
	}
	if _, e := b.ReviewSchedule(input); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}
