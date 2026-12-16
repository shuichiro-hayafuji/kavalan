package consult

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRecurringFollowup(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-03-14", Anchor: 15, Schedule: ScheduleData{Rules: []Series{
		{ID: "private", Category: "動画", First: "2031-12-31", Every: 1, Yen: -12},
		{ID: "other", Category: "音楽", First: "2032-01-20", Every: 1, Yen: -35},
		{ID: "not-yet", Category: "次期以降", First: "2032-02-16", Every: 1, Yen: -45},
		{ID: "income", Category: "収入", First: "2032-01-20", Every: 1, Yen: 120},
	}}}
	old := clone(s)
	const first = `{"Query":{"Kind":"recurring_period","Start":"2031-12-15","End":"2031-12-15"}}`
	const change = `{"Query":{"Kind":"recurring_change","Start":"2032-01-15","End":"2032-01-15"}}`
	const answer = `{"Answer":"2032-03-01"}`
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, first, change, answer))
	if e != nil || !slices.Contains(r.SpendingChoices, "動画だけなら？") || slices.Contains(r.SpendingChoices, "次期以降だけなら？") || slices.Contains(r.SpendingChoices, "収入だけなら？") {
		t.Fatal(e, r)
	}
	for i, step := range []struct{ q, category, period, used string }{
		{"動画だけなら？", "動画", "2032-01-15〜2032-02-14", "利用12円"},
		{"その次の月は？", "動画", "2032-02-15〜2032-03-14", "利用12円"},
		{"その次の月は？", "", "記録範囲外", ""},
		{"全費目で比較", "全費目", "2032-02-15〜2032-03-14", "利用92円"},
		{"その前の月は？", "全費目", "2032-01-15〜2032-02-14", "利用47円"},
		{"未登録だけなら？", "", "見つかりません", ""},
		{"じゃあ、音楽に絞って", "音楽", "2032-01-15〜2032-02-14", "利用35円"},
	} {
		r, e = th.Discuss(t.Context(), s, uint64(i+1), step.q, nil)
		if e != nil || !r.LocalPreview || len(r.Proposals) != 0 || !strings.Contains(r.Text, step.period) || !strings.Contains(r.Text, step.category) || !strings.Contains(r.Text, step.used) {
			t.Fatal(step, e, r)
		}
		if step.category != "" && (len(r.Sources) != 1 || !strings.HasPrefix(r.Sources[0].Scope, step.category+" ・ ")) {
			t.Fatal(step, r.Sources)
		}
	}
	if history := strings.Join(th.previous, ""); strings.Contains(history, "動画") || strings.Contains(history, "音楽") || !strings.Contains(history, "2032-01-15〜2032-02-14") {
		t.Fatal("追加照会の履歴", history)
	}
	if !reflect.DeepEqual(old, s) {
		t.Fatal("家計を変更")
	}
	stale := s
	stale.Version = "updated"
	if _, err := th.Discuss(t.Context(), stale, 8, "その前の月は？", nil); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	if _, err := th.Discuss(t.Context(), s, 8, "他の話", cardSteps(t, answer)); err != nil {
		t.Fatal(err)
	}
	r, e = th.Discuss(t.Context(), s, 9, "動画だけなら？", cardSteps(t, answer))
	if e != nil || r.LocalPreview || len(r.SpendingChoices) > 0 {
		t.Fatal(r, e)
	}
}
func TestRecurringAmbiguousPeriods(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-07-14", Anchor: 15, Schedule: ScheduleData{Rules: []Series{{ID: "v", Category: "動画", First: "2032-03-20", Every: 1, Yen: -15}}}}
	const first = `{"Query":{"Kind":"recurring_period","Start":"2032-03-16","End":"2032-03-16"}}`
	const second = `{"Query":{"Kind":"recurring_period","Start":"2032-05-16","End":"2032-05-16"}}`
	const answer = `{"Answer":"確認しました"}`
	var th Thread
	_, err := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, first, second, first, answer))
	if err != nil {
		t.Fatal(err)
	}
	r, err := th.Discuss(t.Context(), s, 1, "その次の月は？", nil)
	if err != nil || len(r.Sources) != 0 || len(r.SpendingChoices) != 2 {
		t.Fatal(r, err)
	}
	r, err = th.Discuss(t.Context(), s, 2, "6番の期間で", nil)
	if err != nil || len(r.SpendingChoices) != 2 || len(r.Sources) > 0 {
		t.Fatal(r, err)
	}
	r, err = th.Discuss(t.Context(), s, 3, r.SpendingChoices[1], nil)
	if err != nil || len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Scope, "2032-06-15〜2032-07-14") {
		t.Fatal(r, err)
	}
	var mixed Thread
	r, err = mixed.Discuss(t.Context(), s, 0, "複数", cardSteps(t, first, `{"Query":{"Kind":"facts","Start":"2032-03-16","End":"2032-03-16"}}`, answer))
	if err != nil || len(r.SpendingChoices) > 0 {
		t.Fatal(r, err)
	}
}
