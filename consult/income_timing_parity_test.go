package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// 3639fd4の112条件で試算結果、期限と入金予定の除外件数を照合する。
func TestIncomeTimingParity(t *testing.T) {
	h := sha256.New()
	for variant := range 8 {
		for _, all := range []bool{true, false} {
			for _, changes := range [][]IncomeDelay{nil, {{"pay", "2032-02-16", false}}, {{"pay", "2032-03-17", false}}, {{"pay", "2032-03-18", false}}, {{"pay", "", true}}, {{"pay", "2032-02-15", false}}, {{"pay", "", true}, {"pay", "", true}}} {
				s := fundingFixture()
				switch variant {
				case 1:
					s.Facts[0].Confidence = "confirmed"
				case 2:
					s.Facts[0].Yen = yen(-1)
				case 3:
					s.Facts[0].Yen = yen(0)
				case 4:
					s.Facts[0].Confidence = "unknown"
					s.Facts[0].Yen = nil
				case 5:
					s.linked = map[string]string{"pay": "other"}
				case 6:
					s.Evidence = map[string]Evidence{"pay": {Included: true}}
				case 7:
					s.Facts = append(s.Facts, Fact{ID: "extra", Category: "fixture", Date: "2032-03-10", Yen: yen(5), Confidence: "estimated"})
				}
				before := clone(s)
				result, e := s.Funding(FundingRequest{Version: s.Version, ExcludeEstimatedIncome: all, Delays: changes})
				if !reflect.DeepEqual(s, before) {
					t.Fatal("changed")
				}
				if err := json.NewEncoder(h).Encode([]any{result, s.estimatedIncome(s.since(), s.End, "")}); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintln(h, e)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "7cbbf0df8a5c8a4745ebd6833265df95a63d5359abaee24a35002a9917294f3d" {
		t.Fatal(got)
	}
}
