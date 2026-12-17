//go:build postgreschecks

package postgres

import (
	"errors"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestImportReviewAcrossSources(t *testing.T) {
	c := database(t, "import_review")
	if err := Migrate(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	store := NewLedger(testPool(t, "import_review"), owner)
	seed := sampleBook()
	b := openBook(t, store, &seed)
	s := b.Snapshot()
	data := "kind,source,id,date,yen,category,confidence,included\ncard_payment,sample,abc,2032-02-18,-12,交通,estimated,false\n"
	csv, err := s.ParseCSV(consult.CSVInput{Version: s.Version, CSV: data})
	if err != nil || len(csv.Rows) != 1 {
		t.Fatal(err)
	}
	row := csv.Rows[0].Candidate
	row.Select = true
	in := consult.Intake{Version: s.Version, Rows: []consult.Candidate{row}}
	stage := func(id string) consult.ConfirmImport {
		r, e := b.ReviewFacts(in)
		if e != nil || r.ID == "" || len(r.Rows) != 1 || r.Rows[0].Status != csv.Rows[0].Status {
			t.Fatal(e, r.Rows)
		}
		return consult.ConfirmImport{ID: r.ID, Version: s.Version, OperationID: id}
	}
	dropped := stage("drop")
	b.Discard(dropped.ID)
	if _, err := b.Import(dropped); !errors.Is(err, consult.ErrCandidate) {
		t.Fatal(err)
	}
	cmd, old := stage("save"), stage("stale")
	if !reflect.DeepEqual(s, openBook(t, store, nil).Snapshot()) {
		t.Fatal("確認中に保存された")
	}
	first, e := b.Import(cmd)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(old); !errors.Is(e, consult.ErrStale) {
		t.Fatal(e)
	}
	b = openBook(t, store, nil)
	again, e := b.Import(cmd)
	if e != nil || again.Version != first.Version {
		t.Fatal(e)
	}
	after := b.Snapshot()
	if len(after.Facts) != len(s.Facts)+1 {
		t.Fatal("再送で重複")
	}
	amount := int64(-12)
	suggest, e := after.Suggest(consult.FactIntent{Category: "交通", Date: "2032-02-18", Yen: &amount}, "")
	if e != nil || len(suggest.Rows) != 1 {
		t.Fatal(e)
	}
	candidate := suggest.Rows[0].Candidate
	candidate.Select = true
	manual, e := b.ReviewFacts(consult.Intake{Version: after.Version, Rows: []consult.Candidate{candidate}})
	if e != nil || len(manual.Rows) != 1 || manual.ID != "" || manual.Rows[0].Status != "review" || !reflect.DeepEqual(manual.Rows[0].Matches, suggest.Rows[0].Matches) || !reflect.DeepEqual(manual.Rows[0].Matches, []string{row.Fact.ID}) {
		t.Fatal(e, manual.Rows, suggest.Rows)
	}
	if !reflect.DeepEqual(after, openBook(t, store, nil).Snapshot()) {
		t.Fatal("重複の確認前に保存された")
	}
}
