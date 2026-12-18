package statement

import (
	"encoding/csv"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

// 再発行で行順やメモが変わっても、元のファイル内の同日同額の別取引は残す。
func TestMonthlyReissue(t *testing.T) {
	for _, tc := range []struct {
		service      string
		header, want int
	}{{"smbc", 1, 2}, {"amex", 1, 3}, {"myjcb", 6, 2}} {
		t.Run(tc.service, func(t *testing.T) {
			raw, err := os.ReadFile("../../cmd/statement/testdata/" + tc.service + ".csv")
			if err != nil {
				t.Fatal(err)
			}
			rows := strings.Split(strings.TrimSpace(string(raw)), "\n")
			switch tc.service {
			case "smbc":
				rows[2] = "2032/04/10,144,,架空引落甲,712,,"
			case "amex":
				rows = append(rows, rows[2])
			case "myjcb":
				rows = append(rows, rows[7])
				rows[1] = ",,今回のお支払金額合計(￥),244"
				rows[2] = ",,国内ご利用金額合計(￥),330"
			}
			original := []byte(strings.Join(rows, "\n") + "\n")
			slices.Reverse(rows[tc.header:])
			if tc.service == "smbc" {
				rows[1] = strings.TrimSuffix(rows[1], ",,") + ",変更,分類"
			}
			reissue, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(strings.Join(rows, "\r\n") + "\r\n"))
			if err != nil {
				t.Fatal(err)
			}

			inspect := func(first, second []byte) []string {
				t.Helper()
				r, err := MonthlyCharges(tc.service, "sample", [][]byte{first, second}, "2033-01-01")
				if err != nil {
					t.Fatal(err)
				}
				if r.Overlaps != tc.want || len(r.Origins) != tc.want || len(r.Files) != 2 || r.Files[0].Inspected != tc.want || r.Files[1].Inspected != 0 {
					t.Fatal("再発行分と別取引の件数が一致しません")
				}
				out, err := csv.NewReader(strings.NewReader(r.CSV)).ReadAll()
				if err != nil || len(out) != tc.want+1 {
					t.Fatal("照合用CSVの件数が一致しません")
				}
				var ids []string
				used := map[Location]bool{}
				for _, record := range out[1:] {
					id := record[2]
					refs := r.Origins[id]
					if id == "" || slices.Contains(ids, id) || len(refs) != 2 || refs[0].File != 1 || refs[1].File != 2 {
						t.Fatal("元の2ファイルの行を取引ごとに追跡できません")
					}
					for _, loc := range refs {
						if used[loc] || loc.Line <= tc.header || loc.Line > len(rows) {
							t.Fatal("参照元の明細行が範囲外か、複数の取引に割り当てられています")
						}
						used[loc] = true
					}
					ids = append(ids, id)
				}
				slices.Sort(ids)
				return ids
			}
			if !slices.Equal(inspect(original, reissue), inspect(reissue, original)) {
				t.Fatal("取込順で取引IDが変わりました")
			}
		})
	}
}
