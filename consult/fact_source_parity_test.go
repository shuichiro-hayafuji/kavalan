package consult

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// d511d2e の対象期間、確認状況、除外件数を比較する。
func TestFactSourceParity(t *testing.T) {
	h := sha256.New()
	for _, category := range []string{"", "rent", "bill", "salary", "absent"} {
		for _, end := range []string{"2032-02-13", "2032-02-14", "2032-02-15", "2032-02-16"} {
			for _, confidence := range []string{"confirmed", "estimated", "unknown"} {
				s := fixture()
				s.Facts[0].Confidence = confidence
				q := Query{Kind: "facts", Start: s.Start, End: end, Category: category}
				r, err := s.Select(q)
				if err != nil {
					t.Fatal(err)
				}
				src := selectionSource(q, r)
				fmt.Fprintln(h, src.Title, src.Scope, src.Detail, *src.FactQuery)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "13c597049387f7489dbf6b156ef2e250f8f569cdfd33c9869581b3ec5eafb437" {
		t.Fatal(got)
	}
}
