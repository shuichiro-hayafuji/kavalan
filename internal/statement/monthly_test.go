package statement

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

func TestMonthlyCharges(t *testing.T) {
	for _, tc := range []struct {
		service         string
		count, excluded int
		keep            string
		omit            []string
	}{
		{"amex", 2, 2, "架空店", []string{"見本入金", "架空返品", "0.5", "140,"}},
		{"myjcb", 1, 3, "架空店", []string{"130", "見本", "識別情報", "手数料", "変更先", "スキップ"}},
	} {
		raw, err := os.ReadFile("../../cmd/statement/testdata/" + tc.service + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		sjis, err := japanese.ShiftJIS.NewEncoder().Bytes(raw)
		if err != nil {
			t.Fatal(err)
		}
		r, err := MonthlyCharges(tc.service, "abc", [][]byte{sjis, raw})
		if err != nil || r.Excluded != 2*tc.excluded || r.Overlaps != tc.count || strings.Count(r.CSV, tc.keep) != tc.count {
			t.Fatal(tc.service, err, r)
		}
		for _, x := range tc.omit {
			if strings.Contains(r.CSV, x) {
				t.Fatal("unexpected field", x)
			}
		}
		invalid := append([]byte(nil), raw...)
		invalid = append(invalid, []byte("\nwrong\n")...)
		if bad, err := MonthlyCharges(tc.service, "abc", [][]byte{raw, invalid}); err == nil || bad.CSV != "" {
			t.Fatal("partial import")
		}
	}
}
