package consult

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// 旧版の画面・相談が返す計算値と配列の空値も含めて比較する。
func TestFundingParity(t *testing.T) {
	const start, end = "2032-02-13", "2032-03-16"
	var cases []any
	for _, opening := range []int64{0, 100, 500} {
		events := []forecast.Event{
			{ID: "early", Date: start, Yen: yen(-80)},
			{ID: "bill", Date: "2032-02-15", Yen: yen(-70)},
			{ID: "pay", Date: "2032-02-15", Yen: yen(50)},
			{ID: "pending", Date: "2032-02-29"},
			{ID: "later", Date: "2032-03-15", Yen: yen(-65)},
			{ID: "expense", Date: "2032-02-14", Yen: yen(-30), Budget: true},
		}
		a, err := forecast.Project(start, end, 15, opening, events, false)
		if err != nil {
			t.Fatal(err)
		}
		b, err := forecast.ProjectWithHolds(start, end, 15, opening, events, []forecast.Hold{{Date: "2032-03-01", Yen: 10}})
		if err != nil {
			t.Fatal(err)
		}
		current, proposed, increase := application.CompareFunding(a, b, "2032-02-15")
		cases = append(cases, []any{current, proposed, increase})
	}
	got, err := json.MarshalIndent(cases, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/funding-before-m01.json"
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, append(got, '\n')) {
		t.Fatal("移行前の計算結果と一致しません")
	}
}
