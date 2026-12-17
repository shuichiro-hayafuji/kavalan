package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 0ecd78f での照会結果と本人が開いた内訳を比較する。
func TestFactQueryParity(t *testing.T) {
	h := sha256.New()
	s := evidenceFixture(t)
	s.Facts = append(s.Facts, Fact{ID: "out", Category: "固定費", Date: "2032-02-14", Yen: yen(-2), Confidence: "estimated"}, Fact{ID: "unk", Category: "給与", Date: "2032-02-15", Yen: nil, Confidence: "unknown"})
	for _, since := range []string{"", "2032-02-14", "2032-02-15"} {
		s.ForecastStart = since
		for _, category := range []string{"", "給与", "振込先限定", "固定費", "振替", "未定", "対象外"} {
			for _, start := range []string{"2032-02-12", "2032-02-13", "2032-02-14", "2032-02-15"} {
				for _, end := range []string{"2032-02-13", "2032-02-14", "2032-02-15", "2032-02-16"} {
					q := Query{"facts", start, end, category}
					sel, e := s.Select(q)
					rows, err := s.evidenceRows(EvidenceRequest{Version: s.Version, Query: q})
					if err := json.NewEncoder(h).Encode([]any{sel, fmt.Sprint(e), rows, fmt.Sprint(err)}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "47eb9ff64ca1915ca75761cd0a0c9dbcc5f16315d32dc632f346693428f72a16" {
		t.Fatal(got)
	}
}
