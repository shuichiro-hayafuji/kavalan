package consult

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func expenseSample() Snapshot {
	return Snapshot{Version: "v", Anchor: 15, Start: "2032-03-15", End: "2032-04-30", Opening: 40000, Facts: []Fact{
		{ID: "bill", Category: "引落", Date: "2032-04-10", Yen: yen(-15000), Confidence: "confirmed"},
		{ID: "pay", Category: "見込み", Date: "2032-04-14", Yen: yen(2000), Confidence: "estimated"},
		{ID: "later", Category: "次回", Date: "2032-04-15", Yen: yen(100000), Confidence: "confirmed"},
		{ID: "unknown", Category: "日付未定", Date: "", Yen: yen(777), Confidence: "unknown"},
		{ID: "outside", Category: "期限後", Date: "2032-04-16", Yen: nil, Confidence: "unknown"},
	}}
}

func TestExpenseTrialThread(t *testing.T) {
	s := expenseSample()
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := b.StartThread()
	calls := 0
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return b, nil
	}, func(_ context.Context, turn Turn) (string, error) {
		calls++
		raw, _ := json.Marshal(turn)
		if strings.Contains(string(raw), "旅行費") || strings.Contains(string(raw), "30000") || strings.Contains(string(raw), "３万") {
			t.Fatal("一時条件を送信", string(raw))
		}
		switch calls {
		case 1, 4:
			return `{"Query":{"Kind":"period_ends","Start":"2032-03-15","End":"2032-04-14"}}`, nil
		case 2, 5:
			return `{"Answer":"残高の確認"}`, nil
		case 3:
			return `{"Answer":"別の話題"}`, nil
		default:
			t.Fatal(turn.Question)
			return "", ErrStep
		}
	})
	rev := 0
	ask := func(q string) Reply {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"ThreadID": id, "Revision": rev, "Question": q})
		w := request(h, "consult/chat", string(payload))
		var r Reply
		rev++
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Revision != uint64(rev) || len(r.Proposals) != 0 {
			t.Fatal(w.Code, w.Body.String())
		}
		return r
	}
	first := ask("家計期間末の残高")
	r := ask("旅行費5万円を試算して")
	if len(r.Sources) != 0 || !strings.Contains(r.Text, "支払日") || !strings.Contains(r.Text, "2032-04-14") {
		t.Fatal(r.Text)
	}
	r = ask("４月５日")
	if !strings.Contains(r.Text, "27000円から-23000円") || !strings.Contains(r.Text, "追加手取りは0円から25000円") {
		t.Fatal(r.Text)
	}
	r = ask("じゃあ、３万円なら？")
	for _, want := range []string{"2032-04-05", "2032-04-14", "27000円から-3000円", "追加手取りは0円から5000円", "2032-04-10", "未確認の入出金1件"} {
		if !strings.Contains(r.Text, want) {
			t.Fatal(want, r.Text)
		}
	}
	if !r.LocalPreview || len(r.Sources) != 1 || calls != 2 {
		t.Fatal(r, calls)
	}
	ask("別の話題")
	id, _ = b.StartThread()
	rev = 0
	other := ask("通常の家計期間末の残高")
	if !reflect.DeepEqual(first.Sources, other.Sources) || first.Text != other.Text || !reflect.DeepEqual(s, b.Snapshot()) || calls != 5 {
		t.Fatal(first, other, calls)
	}
}

func TestExpenseTrialBounds(t *testing.T) {
	s := expenseSample()
	var th Thread
	for i, c := range []struct{ q, want string }{
		{"4月5日に旅行費を5万円払ったら、4月14日までの残高は？", "-23000円"},
		{"4月15日なら？", "支払日"},
		{"4月16日まで", "127000円から77000円"},
		{"0円なら？", "支出額"},
		{"１００，０００万円なら？", "支出額"},
		{"30,000円なら？", "127000円から97000円"},
		{"2月30日", "支払日"},
		{"4月10日", "127000円から97000円"},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i), c.q, nil)
		if e != nil || !strings.Contains(r.Text, c.want) {
			t.Fatal(i, r.Text, e)
		}
	}
	s.Version = "v2"
	s.Opening += 1000
	if _, e := th.Discuss(t.Context(), s, 8, "3万円なら？", nil); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	r, e := s.Discuss(t.Context(), "4月14日まで、4月10日に旅行費3万円なら？", nil)
	if e != nil || !strings.Contains(r.Text, "28000円から-2000円") {
		t.Fatal(r.Text, e)
	}
	if _, _, ok, _ := s.askExpense("3万円なら", expenseTrial{}, balanceContext{}); ok {
		t.Fatal("別の相談に引き継ぎ")
	}
}

func TestExpenseSelectEnd(t *testing.T) {
	s := expenseSample()

	var th Thread
	_, e := th.Discuss(t.Context(), s, 0, "複数の期間", cardSteps(t, `{"Query":{"Kind":"period_ends","Start":"2032-03-15","End":"2032-04-14"}}`, `{"Query":{"Kind":"month_ends","Start":"2032-04-01","End":"2032-04-30"}}`, `{"Answer":"残高"}`))
	if e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "4月1日に追加支出500円", nil)
	if e != nil || len(r.DraftChoices) != 2 || len(r.Sources) != 0 {
		t.Fatal(r, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, r.DraftChoices[0], nil)
	if e != nil || !strings.Contains(r.Text, "27000円から26500円") {
		t.Fatal(r, e)
	}
}

func TestExpenseTrialBudget(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-14", End: "2032-03-17", Anchor: 15, Opening: 100, Budgets: []Budget{
		{ID: "food", Category: "食費", Start: "2032-03-14", End: "2032-03-17", Mode: "daily", Limit: 40},
		{ID: "hold", Category: "日用品", Start: "2032-03-15", End: "2032-03-17", Mode: "hold", Limit: 15},
		{ID: "later", Category: "交際費", Start: "2032-03-16", End: "2032-03-17", Mode: "dated", Payment: "2032-03-16", Limit: 60},
	}}
	before := clone(s)
	var th Thread
	for i, c := range []struct{ q, want string }{
		{"3月15日まで、3月15日に旅行費100円なら？", "65円から-35円"},
		{"旅行費を50円にして", "65円から15円"},
		{"2032-03-17まで", "-15円から-65円"},
	} {
		r, err := th.Discuss(t.Context(), s, uint64(i), c.q, nil)
		if err != nil || !strings.Contains(r.Text, c.want) || !reflect.DeepEqual(s, before) {
			t.Fatal(i, err, r.Text)
		}
	}
}
