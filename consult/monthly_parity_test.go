package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// 5f2de06 の180条件と候補、要確認、除外、根拠を比較する。
func TestMonthlyParity(t *testing.T) {
	h := sha256.New()
	s := fixture()
	before := clone(s)
	for _, dates := range [][]string{
		{"2031-12-31", "2032-01-31"},
		{"2031-11-30", "2032-01-31"},
		{"2031-11-30", "2031-12-31", "2032-01-31"},
		{"2031-10-30", "2031-12-31", "2032-01-31"},
		{"2031-12-01", "2032-01-09"},
		{"2031-12-15", "2032-01-08"},
		{"2031-12-15", "2032-01-07"},
		{"2031-12-15", "2032-01-22"},
		{"2031-06-30", "2031-07-31"},
		{"2031-07-31", "2031-08-31", "2031-09-30", "2031-10-31", "2031-11-30", "2031-12-31", "2032-01-31"},
	} {
		for _, kind := range []string{"card", "bank", "wallet"} {
			for _, extra := range []int{0, 7, 8} {
				for _, variable := range []bool{true, false} {
					csv := historyHeader
					for i := len(dates) - 1; i >= 0; i-- {
						amount := 7
						if variable && i == len(dates)-1 {
							amount = 12
						}
						csv += fmt.Sprintf("%s,test,a%d,%s,merchant,%d\n", kind, i, dates[i], amount)
						if extra != 0 {
							csv += fmt.Sprintf("%s,test,b%d,%s,merchant,%d\n", kind, i, dates[i], extra)
						}
					}
					r, err := s.Monthly(MonthlyInput{s.Version, csv})
					if err != nil || !reflect.DeepEqual(before, s) {
						t.Fatal(err)
					}
					if err = json.NewEncoder(h).Encode(r); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "9ddb48b4bc809ed92db95f6c6f7a19192d3e6c9ec0cb7f7709283b74a907be4b" {
		t.Fatal(got)
	}
}
