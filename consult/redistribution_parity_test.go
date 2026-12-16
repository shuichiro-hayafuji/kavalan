package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 6cd8552 の未配分、確保済み、配分済みの判定を固定する。
func TestRedistributionParity(t *testing.T) {
	s := Snapshot{Start: "2032-02-01", ForecastStart: "2032-02-14", End: "2032-04-14"}
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, prior := range []string{"unknown", "hold", "daily", "dated"} {
		for _, spent := range []int64{-1, 0, 8, 10, 11} {
			for _, end := range []string{"2032-02-13", "2032-03-14", "2032-05-14"} {
				b := Budget{ID: "a", Category: "費目", Mode: prior, Start: "2032-02-01", End: end, Limit: 10, Spent: spent}
				if prior == "dated" {
					b.Payment = "2032-02-29"
				}
				for _, scheduled := range []bool{false, true} {
					for _, mode := range []string{"", "hold", "choose", "unknown", "daily", "dated"} {
						for _, payment := range []string{"", "2032-02-13", "2032-02-29", "2032-02-30", "2032-04-14", "2032-04-15"} {
							d, e := s.holdDifference(b, HoldPreview{Mode: mode, Payment: payment, Scheduled: scheduled})
							ok := e == nil && s.validRedistribution(d)
							if err := enc.Encode([]any{d, fmt.Sprint(e), ok}); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "806ae655d2d231fd95c63b19c24cce2a764412321a755f9f592ee88e9780a88c" {
		t.Fatal(got)
	}
}
