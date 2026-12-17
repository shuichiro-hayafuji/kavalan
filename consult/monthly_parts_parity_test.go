package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 1a35c68 とまとめ請求の内訳、識別子、支払日とエラーを比較する。
func TestMonthlyPartsParity(t *testing.T) {
	h := sha256.New()
	for _, card := range []string{"", "fixture"} {
		for n := 0; n <= 21; n++ {
			for _, change := range []string{"valid", "duplicate", "blank", "zero", "negative", "lower", "higher"} {
				parent := Series{Category: "合算", ID: "monthly-abc", Yen: -int64(n + 1), Every: 1, First: "2032-02-29", Card: card}
				if card != "" {
					parent.PaymentDay = 15
					parent.MonthsLater = 1
				}
				parts := make([]MonthlyPart, n)
				for i := range parts {
					parts[i] = MonthlyPart{Category: fmt.Sprintf("Item %d", i), Amount: 1}
				}
				if n > 0 {
					parts[0].Amount = 2
					switch change {
					case "duplicate":
						parts[n-1].Category = " item   0 "
					case "blank":
						parts[0].Category = "  "
					case "zero":
						parts[0].Amount = 0
					case "negative":
						parts[0].Amount = -1
					case "lower":
						parts[0].Amount = 1
					case "higher":
						parts[0].Amount = 3
					}
				}
				rows, err := monthlyRules(parent, parts)
				if (err == nil) != (n == 0 || n >= 2 && n <= 20 && change == "valid") {
					t.Fatal(n, change, err)
				}
				raw, e := json.Marshal(rows)
				if e != nil {
					t.Fatal(e)
				}
				fmt.Fprintf(h, "%s %v\n", raw, err)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "a7050cfe160a34f928ad2cdb2fef6af87fef1c2722453acd8f62526e2d38f7a5" {
		t.Fatal(got)
	}
}
