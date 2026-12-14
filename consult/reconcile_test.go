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
			d := Decision{p[0].CSV.ID, p[0].Scheduled.ID, "distinct"}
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
	if _, e := s.reconcile([]Decision{{a.ID, b.ID, "same"}, {a.ID, c.ID, "same"}}); !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
	s.Facts[0].Confidence = "estimated"
	if p, e := s.reconcile(nil); e != nil || len(p) != 2 || p[0].CanLink {
		t.Fatal(e)
	}
}
