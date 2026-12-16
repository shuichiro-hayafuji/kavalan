package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 6bad1ac の手取り訂正の選択肢、順序と件数上限を照合する。
func TestPayAlternativesParity(t *testing.T) {
	h := sha256.New()
	for _, size := range []int{0, 1, 2, 39, 40, 41} {
		for _, kind := range []string{"manual", "series", "csv", "confirmed", "linked", "included", "negative", "mixed"} {
			s := Snapshot{Start: "2032-03-15", End: "2032-05-14", Anchor: 15, Version: "fixture", Evidence: map[string]Evidence{}, linked: map[string]string{}}
			for i := 0; i < size; i++ {
				id := fmt.Sprintf("pay%d", i)
				amount := int64(100 + i)
				confidence := "estimated"
				switch kind {
				case "csv":
					id = "csv/" + id
				case "confirmed":
					confidence = "confirmed"
				case "linked":
					s.linked[id] = "other"
				case "included":
					s.Evidence[id] = Evidence{Included: true}
				case "negative":
					amount = -amount
				}
				if kind == "series" || kind == "mixed" && i%2 == 1 {
					s.Schedule.Rules = append(s.Schedule.Rules, Series{ID: id, Category: "給与", First: "2032-04-15", Every: 1, Yen: amount})
					id = "series/" + id + "/2032-04"
				}
				s.Facts = append(s.Facts, Fact{ID: id, Category: "給与", Date: "2032-04-15", Confidence: confidence, Yen: &amount})
			}
			for _, date := range []string{"2032-04-15", "2032-04-16"} {
				n := int64(240)
				v := FactIntent{Category: "給与", NetIncome: true, Date: date, Yen: &n}
				out, err := s.Suggest(v, "")
				var ids []string
				for i, row := range out.Rows {
					if i > 0 {
						ids = append(ids, row.Candidate.Fact.ID)
					}
				}
				raw, e := json.Marshal(out.Recurring)
				if e != nil {
					t.Fatal(e)
				}
				fmt.Fprintln(h, size, kind, date, ids, len(out.Rows), string(raw), err)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "dcaff919221ea85d71de57001d3ccf0a372ec77daba93c38ca98619c6c1b46f5" {
		t.Fatal(got)
	}
}
