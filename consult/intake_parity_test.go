package consult

import (
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// 同じ取引を手入力とCSVで別々に登録し、版と識別子に依存しない結果を比べる。
func TestIntakeParity(t *testing.T) {
	var manual []Imported
	for _, csv := range []bool{false, true} {
		b := testBook(t)
		start := b.Snapshot()
		for i, n := range []int64{-30, -40, -40} {
			s := b.Snapshot()
			c := Candidate{Fact: Fact{ID: "sample", Category: "引落", Date: "2032-02-16", Yen: yen(n), Confidence: "estimated"}, Evidence: Evidence{Source: "本人"}}
			if csv {
				data := card
				if i > 0 {
					data = strings.Replace(card, "-30", "-40", 1)
				}
				parsed, err := s.ParseCSV(CSVInput{s.Version, header + data})
				if err != nil || len(parsed.Rows) != 1 {
					t.Fatal(err)
				}
				c = parsed.Rows[0].Candidate
			}
			c.Select = true
			in := Intake{Version: s.Version, Rows: []Candidate{c}}
			r, err := b.ReviewFacts(in)
			if err != nil || len(r.Rows) != 1 || r.Rows[0].Status != []string{"new", "updated", "registered"}[i] || !reflect.DeepEqual(b.Snapshot(), s) {
				t.Fatal(csv, i, err)
			}
			if i == 2 {
				if r.ID != "" {
					t.Fatal("duplicate")
				}
				continue
			}
			b.Discard(r.ID)
			if _, err = b.Import(ConfirmImport{r.ID, s.Version, "discarded"}); err != ErrCandidate {
				t.Fatal(err)
			}
			r, err = b.ReviewFacts(in)
			if err != nil || r.ID == "" {
				t.Fatal(err)
			}
			cmd := ConfirmImport{r.ID, s.Version, []string{"first", "second"}[i]}
			old := cmd
			old.Version = "obsolete"
			if _, err = b.Import(old); err != ErrStale {
				t.Fatal(err)
			}
			result, err := b.Import(cmd)
			if err != nil || result.Count != 1 {
				t.Fatal(err)
			}
			again, err := b.Import(cmd)
			if err != nil || !reflect.DeepEqual(again, result) || len(b.Snapshot().Facts) != len(start.Facts)+1 {
				t.Fatal("retry", err)
			}
			result.Version = ""
			if !csv {
				manual = append(manual, result)
			} else if !reflect.DeepEqual(manual[i], result) {
				t.Fatalf("different projection %d", i)
			}
		}
	}
}

func TestIntakeAuthority(t *testing.T) {
	b := testBook(t)
	r, err := b.ReviewFacts(batch())
	if err != nil {
		t.Fatal(err)
	}
	c := ConfirmImport{r.ID, r.Version, "auth"}
	before := b.Snapshot()
	if _, err = b.correctAs(application.ReadOnly, correction{}); err != ErrUnauthorized {
		t.Fatal(err)
	}
	if _, err = b.confirmImport(application.ReadOnly, c); err != ErrUnauthorized || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal(err)
	}
	p := b.pending[r.ID]
	p.state.Version = "older"
	b.pending[r.ID] = p
	if _, err = b.confirmImport(application.Owner, c); err != ErrStale || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal(err)
	}
}
