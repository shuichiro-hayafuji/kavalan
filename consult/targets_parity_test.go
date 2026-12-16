package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 6198fb8 の訂正・確定候補、変更内容とエラーを照合する。
func TestIntentTargetsParity(t *testing.T) {
	h := sha256.New()
	cost, income := int64(-300), int64(500)
	zero, last, bad := 0, 29, 32
	for _, id := range []string{"one", "csv/one", "series/one", "linked", "included"} {
		for _, confidence := range []string{"estimated", "confirmed", "unknown"} {
			s := Snapshot{Start: "2032-01-15", End: "2032-03-14", Anchor: 15, Version: "fixture", Facts: []Fact{
				{ID: id, Category: "会費", Date: "2032-01-31", Confidence: confidence, Yen: &cost},
				{ID: "two", Category: "会費", Date: "2032-02-19", Confidence: "estimated", Yen: &income}},
				Evidence: map[string]Evidence{"included": {Included: true}}, linked: map[string]string{"linked": "other"}}
			for _, target := range []string{"", id, "two", "absent"} {
				for _, v := range []FactIntent{{NextMonthDay: &zero}, {NextMonthDay: &last}, {NextMonthDay: &bad}, {Date: "2032-02-31"}, {Date: "2032-02-22", DebitOnly: true}, {Yen: &income}, {Yen: &cost}, {OriginalDate: "2032-01-31", Confirm: true}, {OriginalDate: "2032-02-19", Confirm: true, NetIncome: true, Yen: &income}, {Date: "2032-01-31"}, {Confirm: true}, {}} {
					v.Update = true
					v.Category = "会費"
					out, err := s.Suggest(v, target)
					raw, e := json.Marshal(out)
					if e != nil {
						t.Fatal(e)
					}
					fmt.Fprintln(h, id, target, string(raw), err)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "decd14adb09a8711ace34c42dad9994fcefd00bec851e8a3cf1ef19713234e9d" {
		t.Fatal(got)
	}
}
