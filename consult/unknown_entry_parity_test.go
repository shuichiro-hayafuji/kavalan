package consult

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// ede3e88 の内訳と個別判定を、残高更新と照合の前後で比較する。
func TestUnknownEntryParity(t *testing.T) {
	h := sha256.New()
	for _, base := range []string{"", "2032-02-14", "2032-02-16"} {
		for _, end := range []string{"2032-02-14", "2032-02-16", "2032-02-18"} {
			for _, d := range []string{"", "2032-02-12", "2032-02-13", "2032-02-14", "2032-02-16", "2032-02-17"} {
				for _, confidence := range []string{"unknown", "confirmed", "estimated"} {
					for _, v := range []*int64{nil, yen(0), yen(-1), yen(1)} {
						for _, state := range []string{"pending", "included", "linked"} {
							s := fixture()
							s.ForecastStart = base
							f := Fact{ID: "extra", Category: "試験", Date: d, Yen: v, Confidence: confidence}
							s.Facts = append(s.Facts, f)
							s.Evidence = map[string]Evidence{"extra": {Included: state == "included"}}
							if state == "linked" {
								s.linked = map[string]string{"extra": "match"}
							}
							n, u := s.unknownCountsThrough(end)
							fmt.Fprintf(h, "%v %d %v\n", s.roomUnknown(f), n, u)
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "80ef8fa21f1911a2f387915bf1c80d446cbdeb1395db2675916d119e6ebde368" {
		t.Fatal(got)
	}
}
