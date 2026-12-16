package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// 881bc99 の360条件で配分結果、変更案、追加照会の選択肢を比較する。
func TestAllocationParity(t *testing.T) {
	h := sha256.New()
	for _, cash := range []int64{0, 25, 41, 48, 81, 105} {
		for _, priority := range []string{"日用品", "交際費"} {
			for _, reserve := range []*int64{nil, yen(0), yen(4), yen(20), yen(999999999)} {
				for _, exclude := range []bool{true, false} {
					for _, spent := range []int64{0, 4, 12} {
						s := stopRoomSample(t)
						s.Opening = cash
						s.Budgets[1].Spent = spent
						before := clone(s)
						r, err := s.allocate(AllocationRequest{Version: s.Version, Priority: priority, Reserve: reserve, ExcludeEstimatedIncome: exclude}, nil)
						if err != nil || !reflect.DeepEqual(before, s) {
							t.Fatal(cash, priority, spent, err)
						}
						if err = json.NewEncoder(h).Encode([]any{r.Text, r.SpendingChoices, r.allocationChanges}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "677fdccc33baa82a18b49d4e3f57a663816d3831a38d6a0ff02173a11a98c6eb" {
		t.Fatal(got)
	}
}
