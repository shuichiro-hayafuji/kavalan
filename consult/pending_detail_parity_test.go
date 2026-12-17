package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 1f24c9d の修正候補と本人が見る識別子、内訳、未確認件数を固定する。
func TestPendingDetailParity(t *testing.T) {
	h := sha256.New()
	s := fixture()
	for _, version := range []string{"v1", "v2"} {
		s.Version = version
		for _, id := range []string{"manual", "csv/a", "purchase/a", "series/a", "bill/a"} {
			for _, condition := range []string{"", "included", "linked"} {
				s.Evidence = map[string]Evidence{id: {Included: condition == "included"}}
				s.linked = nil
				if condition == "linked" {
					s.linked = map[string]string{id: "csv/other"}
				}
				for _, date := range []string{"", s.Start, "2032-02-14", s.End} {
					for _, n := range []*int64{nil, yen(-9), yen(0), yen(2)} {
						s.ForecastStart = "2032-02-14"
						s.Facts = []Fact{{ID: id, Category: "入力", Date: date, Yen: n, Confidence: "unknown"}}
						for _, through := range []string{"2032-02-14", s.End} {
							rows, e := s.evidenceRows(EvidenceRequest{Version: s.Version, Query: Query{Kind: "room_unknown"}, Through: through})
							count, summary := s.unknownCountsThrough(through)
							if err := json.NewEncoder(h).Encode([]any{s.pendingFacts(), s.pendingSummary(), pendingKind(s.Facts[0]), rows, fmt.Sprint(e), count, summary}); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "bd9074182bf5de2ef93d53bc046f8c0af410505135d634aa54dff11a0a0c1301" {
		t.Fatal(got)
	}
}
