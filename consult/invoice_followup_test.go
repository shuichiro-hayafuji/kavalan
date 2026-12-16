package consult

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestInvoiceComparisonFollowup(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-03-14", Anchor: 15, Schedule: ScheduleData{Bills: []Bill{
		{Card: "A", Payment: "2031-12-21", Amount: 20},
		{Card: "A", Payment: "2032-01-18", Amount: 31},
		{Card: "A", Payment: "2032-02-18", Amount: 25},
		{Card: "B", Payment: "2032-01-10", Amount: 99},
	}, BillHistory: map[string]BillRevision{"bill/A/2032-01": {Payment: "2032-01-15", Amount: 36}}}}
	before := clone(s)
	const jan = `{"Query":{"Kind":"invoice_revision","Category":"A","Start":"2032-01-01","End":"2032-01-31"}}`
	const answer = `{"Answer":"別の月 2032-03"}`
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "確認", cardSteps(t, jan, answer))
	if e != nil || !slices.Contains(r.SpendingChoices, "前月比は？") {
		t.Fatal(e, r)
	}
	for i, step := range []struct{ question, detail, scope string }{
		{"では前月比は？", "前月比 +11円", "2031-12-15〜2032-01-31"},
		{"翌月は？", "前月比 -6円", "2032-01-01〜2032-02-29"},
		{"じゃあ、前回比は？", "前回の記録なし", "2032-02-01〜2032-02-29"},
		{"前月は？", "前回比 -5円", "2032-01-01〜2032-01-31"},
		{"前の月は？", "前回の記録なし", "2031-12-15〜2031-12-31"},
		{"前月比は？", "予測期間外", ""},
		{"その次の月は？", "前回比 -5円", "2032-01-01〜2032-01-31"},
	} {
		r, e = th.Discuss(t.Context(), s, uint64(i+1), step.question, nil)
		if e != nil || !r.LocalPreview || !strings.Contains(r.Text, step.detail) || len(r.Proposals) > 0 || strings.Contains(r.Text, "99円") {
			t.Fatal(i, e, r)
		}
		if step.scope != "" && (len(r.Sources) != 1 || r.Sources[0].Scope != "A ・ "+step.scope) || step.scope == "" && len(r.Sources) > 0 {
			t.Fatal(i, r.Sources)
		}
	}
	if !reflect.DeepEqual(before, s) || strings.Contains(strings.Join(th.previous, ""), "31円") {
		t.Fatal("保存内容または会話履歴")
	}
	stale := s
	stale.Version = "new"
	if _, e := th.Discuss(t.Context(), stale, 8, "翌月は？", nil); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	if _, e := th.Discuss(t.Context(), s, 8, "別の相談", cardSteps(t, answer)); e != nil {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 9, "翌月は？", cardSteps(t, answer))
	if e != nil || r.LocalPreview || len(r.SpendingChoices) != 0 {
		t.Fatal(e, r)
	}
}

func TestInvoiceChoice(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-03-14", Anchor: 15}
	const jan = `{"Query":{"Kind":"invoice_revision","Category":"A","Start":"2032-01-01","End":"2032-01-31"}}`
	const two = `{"Query":{"Kind":"invoice_revision","Category":"B","Start":"2031-12-15","End":"2032-01-31"}}`
	const answer = `{"Answer":"確認しました"}`
	var th Thread
	if _, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, jan, two, answer)); e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "翌月は？", nil)
	if e != nil || len(r.SpendingChoices) != 2 || len(r.Sources) != 0 {
		t.Fatal(e, r)
	}
	r, e = th.Discuss(t.Context(), s, 2, r.SpendingChoices[1], nil)
	if e != nil || len(r.Sources) != 1 || r.Sources[0].Scope != "B ・ 2032-02-01〜2032-02-29" {
		t.Fatal(e, r)
	}
	partial := strings.Replace(jan, "01-01", "01-07", 1)
	r, e = th.Discuss(t.Context(), s, 3, "期間指定", cardSteps(t, partial, answer))
	if e != nil || len(r.SpendingChoices) != 0 {
		t.Fatal(e, r)
	}
	r, e = th.Discuss(t.Context(), s, 4, "前月比は？", nil)
	if e != nil || len(r.Sources) > 0 || !strings.Contains(r.Text, "月の一部") {
		t.Fatal(e, r)
	}
}
