package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// 移行前の 2bc57c7 で生成。日別残高、除外理由、期間集計、未配分額を照合する。
func TestProjectionParity(t *testing.T) {
	s := Snapshot{Version: "fixture", Start: "2031-12-15", End: "2032-06-14", Anchor: 15, AsOf: "2031-12-15T10:00:00+09:00", BalanceSource: "sample", Opening: 100,
		Facts: []Fact{
			{ID: "paid", Category: "反映済み", Date: "2031-12-15", Yen: yen(-60), Confidence: "confirmed"},
			{ID: "card", Category: "翌月引落", Date: "2032-01-10", Yen: yen(-45), Confidence: "confirmed"},
			{ID: "pending", Category: "未確認", Date: "2032-01-12", Yen: yen(95), Confidence: "unknown"},
			{ID: "unknown", Category: "日付未定", Date: "", Yen: yen(155), Confidence: "unknown"},
			{ID: "missing", Category: "金額未定", Date: "2032-02-29", Yen: nil, Confidence: "unknown"},
			{ID: "pay", Category: "入金", Date: "2032-02-15", Yen: yen(80), Confidence: "estimated"},
			{ID: "late", Category: "見通しの後", Date: "2032-06-15", Yen: yen(-80), Confidence: "estimated"},
		},
		Evidence: map[string]Evidence{"paid": {Source: "sample", Included: true}},
		Budgets: []Budget{
			{"home", "日用品", "2031-12-15", "2032-01-14", 50, 45, "dated", "2032-01-10"},
			{"reserve", "交際費", "2032-01-15", "2032-02-14", 20, 0, "hold", ""},
			{"unset", "その他", "2032-02-15", "2032-03-14", 32, 0, "unknown", ""},
		},
		Purchases: []Purchase{{"one", "home", "2031-12-21", "card", "card", "sample", 45}},
	}
	first, _ := time.Parse(time.DateOnly, s.Start)
	for i := 0; i < 6; i++ {
		start := first.AddDate(0, i, 0)
		s.Budgets = append(s.Budgets, Budget{ID: start.Format(time.DateOnly), Category: "食費", Start: start.Format(time.DateOnly), End: start.AddDate(0, 1, -1).Format(time.DateOnly), Limit: 39, Mode: "daily"})
	}
	book, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	old := book.Snapshot()
	screen, err := s.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	changes := []Change{{ID: s.Start, Limit: yen(31)}}
	preview, err := s.Compare(changes)
	if err != nil {
		t.Fatal(err)
	}
	if len(screen.Planned.Days) != 183 || !reflect.DeepEqual(screen.Required, preview.Required) || !reflect.DeepEqual(screen.Planned, preview.Current.Forecast) {
		t.Fatal("screen")
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	thread, err := book.thread(id)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := thread.Discuss(t.Context(), book.Snapshot(), 0, "食費を調整", cardSteps(t, `{"Query":{"Kind":"budgets","Start":"2031-12-15","End":"2032-01-14","Category":"食費"}}`, `{"Preview":{"Version":"fixture","Changes":[{"ID":"2031-12-15","Limit":31}]}}`, `{"Answer":"試算しました。"}`))
	if err != nil || len(reply.Proposals) != 1 || !reflect.DeepEqual(reply.Proposals[0].Result, preview) {
		t.Fatal("chat", err)
	}
	if !reflect.DeepEqual(s, old) || !reflect.DeepEqual(book.Snapshot(), old) {
		t.Fatal("試算で保存内容が変化")
	}
	want := map[string]string{
		"required": "724149d03fff10958de013ff3bd737497a03ea13fa84209b8e228984c9e93ba3",
		"current":  "6a659104a694eb05874fd9176483b68fbaba5673ad85907752b81fde43c9c445",
		"proposed": "bea0a5f52560eee2fa863108d880ded770623e239a6125877133a72be8072a3b",
		"entries":  "63099894d1060b991910fc97558b99114835cd7265d4b17bdbcc547683616904",
	}
	for name, value := range map[string]any{"required": screen.Required, "current": preview.Current, "proposed": preview.Proposed, "entries": screen.Entries} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != want[name] {
			t.Errorf("%s %s", name, got)
		}
	}
}
