package consult_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
)

// 3f10786 での行番号、候補、確認が必要な理由を照合する。
func TestLineReviewParity(t *testing.T) {
	h := sha256.New()
	cost, salary := int64(-300), int64(500)
	s := consult.Snapshot{Start: "2032-01-15", End: "2032-03-14", Anchor: 15, Version: "fixture", Facts: []consult.Fact{
		{ID: "one", Category: "会費", Date: "2032-01-31", Confidence: "estimated", Yen: &cost},
		{ID: "two", Category: "給与", Date: "2032-02-19", Confidence: "estimated", Yen: &salary}}}
	for _, text := range []string{"2月18日に交通費を700円支払い", "2月20日に給与は額面800円、手取り600円", "2月19日の給与は手取り400円で確定", "会費を翌月に変更", "会費の支払日を翌月29日に変更", "2月30日に会費を300円支払い", "2月19日の給与を2月20日に変更", "来年2月1日に会費を300円支払い"} {
		b, e := input.Split("\r\n" + text + "\r\n\r\n 2月20日に給与を額面800円入金")
		if e != nil {
			t.Fatal(e)
		}
		for _, items := range [][]*input.Fields{nil, {}, {nil, nil}, {{Action: "add", Category: "交通費", Date: "2月18日", Direction: "out", Amount: "700円"}, nil}, {{Action: "add", Category: "交通費", Date: "2月18日", Direction: "out", Amount: "70円"}, nil}} {
			result, err := s.Candidates(b, items)
			// 毎回発行される新規IDだけを固定し、訂正先のIDは比較する。
			for _, group := range result.Groups {
				for i := range group.Choices {
					f := &group.Choices[i].Candidate.Fact
					if strings.HasPrefix(f.ID, "manual/") && len(f.ID) > len("manual/") {
						f.ID = "manual/fixture"
					}
				}
			}
			raw, e := json.Marshal(result)
			if e != nil {
				t.Fatal(e)
			}
			fmt.Fprintln(h, text, string(raw), err)
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "5f1cb35ebe5a21f0cdbea7758ad0d3e67ce5ffc2a5c303b58f0bf0ff7bbe7333" {
		t.Fatal(got)
	}
}
