package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// cb7a5e7 で複数期間にまたがる編集の対象・配分・確認文を固定する。
func TestBudgetEditParity(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-02-15", End: "2032-04-14", Opening: 300, Anchor: 15}
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, second := range []bool{false, true} {
		rows := []NewBudgetRow{{Category: "食費", Mode: "rate", Start: s.Start, Yen: yen(3)}, {Category: "日用品", Mode: "dated", Start: s.Start, Payment: "2032-02-29", Yen: yen(20)}}
		if second {
			rows = append(rows, NewBudgetRow{Category: "日用品", Mode: "hold", Start: "2032-03-15", Yen: yen(15)})
		}
		p, e := s.newBudget(NewBudgetPreview{Version: s.Version, Rows: rows})
		if e != nil {
			t.Fatal(e)
		}
		for _, keep := range []bool{false, true} {
			for _, cat := range []string{"食費", "日用品", "なし"} {
				for _, start := range []string{"", s.Start, "2032-03-15"} {
					for _, n := range []*int64{nil, yen(-1), yen(0), yen(3), yen(7)} {
						edit := BudgetEdit{Category: cat, Start: start, Yen: n}
						for _, changes := range [][]BudgetEdit{{edit}, {edit, edit}, {edit, {Category: "食費", Yen: yen(2)}}} {
							trial, msg, e := s.editNew(p.Result.Differences, NewBudgetRevision{Version: s.Version, KeepFood: keep, Edits: changes})
							if e := enc.Encode([]any{trial.Result.Differences, msg, fmt.Sprint(e)}); e != nil {
								t.Fatal(e)
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "3b3b6dfab95f7e17e0006e34fbadb710aee0413b0699a32e5f2ca86a74acc994" {
		t.Fatal(got)
	}
}

// 金額が復元できなかった案を編集しても、確認文の組み立てで欠損値を参照しない。
func TestEditIncompleteDraft(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-02-15", End: "2032-03-14", Anchor: 15}
	row := NewBudgetRow{Category: "会費", Start: s.Start, Mode: "hold"}
	change := NewBudgetRevision{Version: s.Version, Edits: []BudgetEdit{{Category: row.Category, Yen: yen(5)}}}
	_, _, err := s.editNew([]Difference{{Category: row.Category, Start: row.Start, New: &row}}, change)
	if err != ErrChange {
		t.Fatal(err)
	}
}
