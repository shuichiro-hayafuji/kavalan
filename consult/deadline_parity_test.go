package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// a237a4c の照会期限の選択、確認待ちの支出と表示候補を固定する。
func TestDeadlineParity(t *testing.T) {
	h := sha256.New()
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "test", Category: "費目", Date: "2032-02-15", Yen: yen(-14), Confidence: "unknown"})
	steps := []string{"未確認の内訳は", expenseNeed, "2032-02-14まで", "2032-02-15", "2月16日まで", "2032-02-14までの未確認の内訳", "2月15日までの" + expenseNeed, "他の質問"}
	for _, ends := range [][]string{nil, {"2032-02-14"}, {"2032-02-14", "2032-02-15"}} {
		var start balanceContext
		for _, d := range ends {
			start.record(d)
		}
		for _, a := range steps {
			r, _ := start.follow(s, a)
			for _, b := range steps {
				next, ok := r.balance.follow(s, b)
				if err := json.NewEncoder(h).Encode([]any{r, next, ok}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "d904e20afc6f6975226071193aa07b121bf437311ab319c8e96b664c69bbb3f1" {
		t.Fatal(got)
	}
}
