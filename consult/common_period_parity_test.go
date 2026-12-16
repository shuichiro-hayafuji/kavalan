package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 277a119 で照会済み費目の期間候補、表示順、未照会や重複への応答を固定する。
func TestCommonPeriodParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, anchor := range []int{1, 15, 28} {
		for i := 0; i < 8; i++ {
			s := Snapshot{Start: "2032-01-01", ForecastStart: "2032-01-22", End: "2032-04-08", Anchor: anchor, Version: "v"}
			for j, day := range []string{"2032-01-24", "2032-02-29", "2032-04-01"} {
				if i&(1<<j) != 0 {
					s.Budgets = append(s.Budgets, Budget{Category: []string{"食費", "会費", "食費"}[j], Start: day, End: day})
				}
			}
			for _, mode := range []string{"daily", "rate", "dated", "hold", "unknown"} {
				for _, cat := range []string{"会費", "食費", "未照会"} {
					for _, n := range []int64{-1, 0, 8, 1000000000} {
						rows := []RepeatedBudgetRow{{Category: "食費", Mode: mode, Yen: &n}, {Category: cat, Mode: "dated", Yen: yen(6)}}
						r, e := s.choosePeriods(ChooseBudgetPeriods{Version: "v", Rows: rows}, map[string]bool{"会費": true, "食費": true}, Reply{})
						if err := enc.Encode([]any{r.Text, r.DraftChoices, fmt.Sprint(e)}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "8eefef753a8e0fbae14f7349d2a7ebdc408af7e4a137946d521cc982e27bd7f3" {
		t.Fatal(got)
	}
}
