package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func monthOptions(t *testing.T, b *consult.Book, line string, model extractFunc) group {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"Text": line})
	r := httptest.NewRequest("POST", "/v1/facts/extract", strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	extractHandler(b, model)(w, r)
	var out groups
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Groups) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	return out.Groups[0]
}

func TestNextMonthOptions(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	const line = "固定費の支払日を翌月１０日に変更"
	model := func(_ context.Context, lines []string) (string, error) {
		if len(lines) != 1 || lines[0] != line {
			t.Fatal(lines)
		}
		return `[{"Action":"add","Category":"固定費","Date":"4月3日","Amount":"999円","Direction":"out"}]`, nil
	}
	group := monthOptions(t, b, line, model)
	if len(group.Choices) != 6 || group.Problem != "" {
		t.Fatal(group)
	}
	for i, row := range group.Choices {
		original := before.Facts[2*i]
		if row.Before == nil || row.Before.ID != original.ID || row.Candidate.Select || row.Candidate.Fact.ID != original.ID || row.Status != "updated" || *row.Candidate.Fact.Yen != *original.Yen || row.Candidate.Fact.Date != "2032-"+[]string{"04", "05", "06", "07", "08", "09"}[i]+"-10" {
			t.Fatal(i, row)
		}
	}
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("saved during selection")
	}
	chosen := group.Choices[1].Candidate
	chosen.Select = true
	input := consult.Intake{Version: before.Version, Rows: []consult.Candidate{chosen}}
	review, e := b.ReviewFacts(input)
	if e != nil || review.ID == "" {
		t.Fatal(e)
	}
	b.Discard(review.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("discard changed ledger")
	}
	review, e = b.ReviewFacts(input)
	if e != nil {
		t.Fatal(e)
	}
	confirm := consult.ConfirmImport{ID: review.ID, Version: before.Version, OperationID: "month-shift"}
	saved, e := b.Import(confirm)
	if e != nil || saved.Count != 1 {
		t.Fatal(e)
	}
	again, e := b.Import(confirm)
	if e != nil || again.Version != saved.Version {
		t.Fatal(e)
	}
	before.Facts[2] = chosen.Fact
	if !reflect.DeepEqual(before.Facts, b.Snapshot().Facts) {
		t.Fatal("different target or extra changes")
	}
}

func TestNextMonthCalendar(t *testing.T) {
	amount := int64(-70)
	s := consult.Snapshot{Version: "v", Anchor: 15, Start: "2031-12-15", End: "2032-03-14", Facts: []consult.Fact{
		{ID: "dec", Category: "会費", Date: "2031-12-31", Yen: &amount, Confidence: "estimated"},
		{ID: "jan", Category: "会費", Date: "2032-01-31", Yen: &amount, Confidence: "estimated"},
		{ID: "old", Category: "会費", Date: "2031-11-30", Yen: &amount, Confidence: "estimated"},
		{ID: "future", Category: "会費", Date: "2032-04-30", Yen: &amount, Confidence: "estimated"},
		{ID: "none", Category: "会費", Yen: &amount, Confidence: "unknown"},
	}}
	b, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	invalid := monthOptions(t, b, "会費を翌月に変更", nil)
	if len(invalid.Choices) != 0 || !strings.Contains(invalid.Problem, "変更前の日付") {
		t.Fatal(invalid)
	}
	valid := monthOptions(t, b, "会費の引落しを翌月29日に延期", nil)
	if len(valid.Choices) != 2 || valid.Choices[0].Candidate.Fact.Date != "2032-01-29" || valid.Choices[1].Candidate.Fact.Date != "2032-02-29" {
		t.Fatal(valid)
	}
	explicit := monthOptions(t, b, "12月31日の会費を翌月に変更", nil)
	if len(explicit.Choices) != 1 || explicit.Choices[0].Candidate.Fact.Date != "2032-01-31" {
		t.Fatal(explicit)
	}
	for _, line := range []string{"会費を翌月0日に変更", "会費を翌月32日に変更", "会費を翌月10日と翌月15日に変更", "会費を翌月に変更しない", "会費を翌月に変更して確定"} {
		if result := monthOptions(t, b, line, nil); len(result.Choices) != 0 {
			t.Fatal(line, result)
		}
	}
	s.Facts = s.Facts[:1]
	b, e = consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	only := monthOptions(t, b, "会費を翌月に変更", nil)
	if len(only.Choices) != 1 || only.Choices[0].Candidate.Fact.Date != "2032-01-31" || only.Choices[0].Candidate.Select {
		t.Fatal(only)
	}
}
