package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestEvidenceGroups(t *testing.T) {
	sel := FactSelection{Facts: []domain.Fact{{ID: "first"}, {ID: "csv"}, {ID: "second"}, {ID: "pair"}, {ID: "alone"}}, Links: []FactLink{{Scheduled: "alone"}, {Scheduled: "pair", CSV: "csv"}}, Excluded: map[string]string{"pair": "照合済み"}}
	rows := sel.Evidence()
	if len(rows) != 5 || rows[0].Group != 1 || !rows[0].Outside || rows[0].Fact.ID != "alone" || rows[1].Group != 2 || rows[1].Role != "予定" || rows[1].Reason != "照合済み" || rows[2].Role != "明細" || rows[2].Group != 2 || rows[2].Outside || rows[3].Fact.ID != "first" || rows[4].Fact.ID != "second" {
		t.Fatal(rows)
	}
}

func TestTrialEvidenceMatchesCounts(t *testing.T) {
	w := domain.Window{Start: "2032-02-14", End: "2032-02-16"}
	due := "2032-02-15"
	debit, income := int64(-7), int64(2)
	entries := []domain.Entry{
		{Fact: domain.Fact{ID: "a", Category: "支出", Date: due, Yen: &debit, Confidence: "unknown"}},
		{Fact: domain.Fact{ID: "b", Category: "収入", Date: w.Start, Yen: &income, Confidence: "unknown"}},
		{Fact: domain.Fact{ID: "c", Category: "未定", Confidence: "unknown"}},
		{Fact: domain.Fact{ID: "d", Category: "次回", Date: w.End, Yen: &debit, Confidence: "unknown"}},
	}
	events, err := domain.Events(entries)
	if err != nil {
		t.Fatal(err)
	}
	trialWindow := w
	trialWindow.End = due
	trial, err := trialWindow.PendingExpenses(entries, events, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	trial.Apply(events, flags)
	rows := UnknownEvidence(w, entries, due, flags)
	n, unknown := w.UnknownThrough(entries, due)
	if n != 3 || len(rows) != n || unknown.Debit != 1 || unknown.Undated != 1 || trial.Count() != 1 || !rows[0].TrialDebit || rows[0].Role != "出金" || rows[1].TrialDebit || rows[1].Role != "入金" || rows[2].Role != "入出金" || rows[2].TrialDebit {
		t.Fatal(rows, unknown)
	}
}
