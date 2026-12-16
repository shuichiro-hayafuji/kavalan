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
		r, err := MonthlyCharges(tc.service, "abc", [][]byte{sjis, raw}, "2032-03-15")
		if err != nil || r.Excluded != 2*tc.excluded || r.Overlaps != tc.count || strings.Count(r.CSV, tc.keep) != tc.count {
			t.Fatal(tc.service, err, r)
		}
		if len(r.Origins) != tc.count {
			t.Fatal(r.Origins)
		}
		if tc.service == "myjcb" {
			for _, refs := range r.Origins {
				if len(refs) != 2 || refs[0] != (Location{1, 8}) || refs[1] != (Location{2, 8}) {
					t.Fatal(refs)
				}
			}
		}
		for _, x := range tc.omit {
			if strings.Contains(r.CSV, x) {
				t.Fatal("unexpected field", x)
			}
		}
		invalid := append([]byte(nil), raw...)
		invalid = append(invalid, []byte("\nwrong\n")...)
		if bad, err := MonthlyCharges(tc.service, "abc", [][]byte{raw, invalid}, "2032-03-15"); err == nil || !strings.HasPrefix(err.Error(), "ファイル2　") || bad.CSV != "" {
			t.Fatal("partial import")
		}
	}
}

func TestMonthlyFileAudit(t *testing.T) {
	for _, tc := range []struct {
		service string
		reasons map[int]string
	}{
		{"myjcb", map[int]string{7: "スキップ払い", 9: "利用日・利用額の不足", 10: "支払方法の変更・訂正"}},
		{"amex", map[int]string{2: "返金・入金などのマイナス明細", 5: "返金・入金などのマイナス明細"}},
	} {
		raw, err := os.ReadFile("../../cmd/statement/testdata/" + tc.service + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		r, err := MonthlyCharges(tc.service, "abc", [][]byte{raw, raw}, "2032-01-15")
		if err != nil || len(r.Files) != 2 || r.Excluded != 2*len(tc.reasons) {
			t.Fatal(err, r)
		}
		for i, f := range r.Files {
			if f.Rows != 4 || f.Inspected != 0 {
				t.Fatal(i, f)
			}
			seen := map[int]string{}
			for _, reason := range f.Omissions {
				for _, line := range reason.Lines {
					if seen[line] != "" {
						t.Fatal("duplicate reason", line)
					}
					seen[line] = reason.Reason
					want := tc.reasons[line]
					if want == "" {
						want = []string{"基準日以後の利用", "ファイル1と重複"}[i]
					}
					if reason.Reason != want {
						t.Fatal(i, line, reason, want)
					}
				}
			}
			if len(seen) != f.Rows {
				t.Fatal(i, seen)
			}
		}
	}
}

func TestMonthlyAuditPreservesLineNumbers(t *testing.T) {
	h := "利用日,データ処理日,利用内容,金額,海外通貨利用金額,換算レート\r\n"
	row := "2032/1/1,2032/1/3,\"見本\n支払い\",50,,\r\n"
	neg := "2032/1/3,2032/1/4,見本,-1,,\r\n"
	r, e := MonthlyCharges("amex", "a", [][]byte{[]byte(h + row + "\r\n" + neg), []byte(h + row + row)}, "2032-02-01")
	if e != nil || len(r.Files) != 2 || r.Files[0].Omissions[0].Lines[0] != 5 || r.Files[1].Omissions[0].Lines[0] != 2 || r.Files[0].Inspected != 1 || r.Files[1].Inspected != 1 || r.Overlaps != 1 {
		t.Fatal(e, r)
	}
}
