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

func TestBalanceEvidenceConversation(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-03-15", End: "2032-04-30", Facts: []Fact{
		{ID: "u", Category: "日付なし", Date: "", Yen: yen(123456), Confidence: "unknown"},
		{ID: "d", Category: "未確定の出金", Date: "2032-04-15", Yen: yen(-654321), Confidence: "unknown"},
		{ID: "later", Category: "対象外の記録", Date: "2032-04-16", Yen: nil, Confidence: "unknown"},
		{ID: "income", Category: "給与", Date: "2032-04-15", Yen: yen(10), Confidence: "confirmed"},
	}}
	book, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	next := func(_ context.Context, turn Turn) (string, error) {
		calls++
		raw, _ := json.Marshal(turn)
		for _, private := range []string{"日付なし", "未確定の出金", "123456", "654321", "対象外の記録", "FactQuery", "照会と試算"} {
			if strings.Contains(string(raw), private) {
				t.Fatal("モデルに内訳を送信", private)
			}
		}
		switch calls {
		case 1:
			return `{"Query":{"Kind":"period_ends","Start":"2032-03-15","End":"2032-04-30"}}`, nil
		case 2:
			return `{"Query":{"Kind":"before_paydays","Start":"2032-04-14","End":"2032-04-15"}}`, nil
		case 3:
			return `{"Answer":"残高の比較です。"}`, nil
		case 4:
			if turn.Question != "別の話題" {
				t.Fatal("追加照会を送信", turn.Question)
			}
			return `{"Answer":"話題を変えます。"}`, nil
		default:
			t.Fatal(calls)
			return "", ErrStep
		}
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("書き込み")
		}
		return book, nil
	}, next)
	var rev uint64
	ask := func(q string) Reply {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"Question": q, "ThreadID": id, "Revision": rev})
		w := request(h, "consult/chat", string(body))
		var r Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Revision != rev+1 || len(r.Proposals) != 0 {
			t.Fatal(w.Code, w.Body.String())
		}
		rev = r.Revision
		return r
	}
	first := ask("家計期間末と給料日前日の残高を比較")
	if len(first.DraftChoices) != 1 || len(first.Sources) != 2 {
		t.Fatal(first)
	}
	prompt := ask(first.DraftChoices[0])
	if len(prompt.DraftChoices) != 2 || !strings.Contains(prompt.Text, "どの時点") || len(prompt.Sources) != 0 {
		t.Fatal(prompt)
	}
	retry := ask("４月１６日まで")
	if !reflect.DeepEqual(retry.DraftChoices, prompt.DraftChoices) || len(retry.Sources) != 0 {
		t.Fatal(retry)
	}
	for i, q := range []string{"４月１４日まで", retry.DraftChoices[1]} {
		r := ask(q)
		if len(r.Sources) != 1 || r.Sources[0].FactQuery == nil || !reflect.DeepEqual(r.Sources[0].FactQuery, first.Sources[i].FactQuery) || !r.LocalPreview || strings.Contains(r.Text, "654321") {
			t.Fatal(r)
		}
		body, _ := json.Marshal(EvidenceRequest{Version: r.Version, Query: *r.Sources[0].FactQuery})
		w := request(h, "consult/evidence", string(body))
		var rows []EvidenceRow
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != i+1 || rows[0].Date != "" || i == 1 && rows[1].Role != "出金" {
			t.Fatal(w.Code, rows)
		}
	}
	ask("別の話題")
	if calls != 4 || !reflect.DeepEqual(book.Snapshot(), s) {
		t.Fatal(calls)
	}
}

func TestBalanceEvidenceScope(t *testing.T) {
	s := fixture()
	q := *s.balanceEvidence(s.End)
	if _, err := s.Select(q); err == nil {
		t.Fatal("モデルの明細照会")
	}
	for _, bad := range []EvidenceRequest{
		{Version: s.Version, Query: q, IncludeAwaitingExpenses: true},
		{Version: s.Version, Query: q, SeparatePendingCards: true},
		{Version: s.Version, Query: Query{Kind: q.Kind, Start: s.Start, End: "2032-02-17"}},
		{Version: s.Version, Query: Query{Kind: q.Kind, Start: s.Start, End: "2032-02-12"}},
		{Version: s.Version, Query: Query{Kind: q.Kind, Start: s.Start, End: s.End, Category: "food"}},
		{Version: s.Version, Query: Query{Kind: q.Kind, Start: "2032-02-14", End: s.End}},
	} {
		if _, err := s.evidenceRows(bad); !errors.Is(err, ErrCandidate) {
			t.Fatal(bad, err)
		}
	}
	if _, err := s.evidenceRows(EvidenceRequest{Version: "old", Query: q}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	var c balanceContext
	c.record(s.End)
	c.record(s.End)
	c.record("")
	r, ok := c.follow(s, "未確認の内訳")
	if !ok || len(r.Sources) != 1 || r.Sources[0].FactQuery.End != s.End || len(r.DraftChoices) != 0 {
		t.Fatal(r)
	}
	s.Facts = nil
	if r, ok := c.follow(s, "未確認の内訳"); !ok || len(r.Sources) != 0 || !strings.Contains(r.Text, "ありません") {
		t.Fatal(r)
	}
}

func TestReaskWithLatestFacts(t *testing.T) {
	const end = "2032-04-14"
	s := Snapshot{Version: "before", Start: "2032-03-15", End: "2032-04-30", Anchor: 15, Facts: []Fact{
		{ID: "selected", Category: "private", Date: end, Yen: yen(-15), Confidence: "unknown"},
		{ID: "undated", Category: "private", Date: "", Yen: yen(23), Confidence: "unknown"},
		{ID: "later", Category: "private", Date: "2032-04-15", Yen: yen(-300), Confidence: "unknown"},
	}}
	c := balanceContext{Ends: []string{end, s.End}}
	prompt, _ := c.follow(s, "未確認の内訳は")
	if prompt.ReaskQuestion != "" || len(prompt.DraftChoices) != 2 {
		t.Fatal(prompt)
	}
	detail, ok := prompt.balance.follow(s, "4月14日まで")
	if !ok || detail.ReaskQuestion != end+"までの未確認の内訳は？" {
		t.Fatal(detail)
	}
	funding, ok := detail.balance.follow(s, expenseNeed)
	if !ok || funding.ReaskQuestion != end+"までの"+expenseNeed+"？" || len(funding.Funding) != 1 || funding.Funding[0].PendingCount != 1 {
		t.Fatal(funding)
	}
	s.Version = "after"
	s.Facts[0].Confidence = "confirmed"
	before := clone(s)
	ask := func(q string) Reply {
		t.Helper()
		thread := new(Thread)
		r, err := thread.Discuss(t.Context(), s, 0, q, func(context.Context, Turn) (string, error) { t.Fatal("外部照会"); return "", ErrStep })
		if err != nil || !r.LocalPreview || r.Version != s.Version || len(r.Proposals) != 0 || strings.Contains(r.Text, "private") || strings.Contains(thread.previous[0], end) {
			t.Fatal(err, r)
		}
		return r
	}
	r := ask(detail.ReaskQuestion)
	if len(r.Sources) != 1 || r.Sources[0].FactQuery == nil || *r.Sources[0].FactQuery != *s.balanceEvidence(end) {
		t.Fatal(r)
	}
	rows, err := s.evidenceRows(EvidenceRequest{Version: s.Version, Query: *r.Sources[0].FactQuery})
	if err != nil || len(rows) != 1 || rows[0].Date != "" {
		t.Fatal(err, rows)
	}
	r = ask(funding.ReaskQuestion)
	if len(r.Funding) != 1 || r.Funding[0].Through != end || r.Funding[0].PendingCount != 0 || r.Funding[0].Current.Total != 15 || r.Funding[0].Proposed.Total != 15 {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(s, before) {
		t.Fatal("再照会で家計が変化")
	}
	for _, q := range []string{"2032-05-01までの未確認の内訳は？", "2032-02-30までの" + expenseNeed + "？"} {
		r := ask(q)
		if len(r.Sources)+len(r.Funding) != 0 || !strings.Contains(r.Text, "年月日") {
			t.Fatal(r)
		}
	}
}

func TestReaskDateSelection(t *testing.T) {
	s := Snapshot{Version: "demo", Start: "2032-01-10", End: "2033-01-10", Anchor: 15}
	var empty balanceContext
	for _, q := range []string{"4月14日まで", "未確認の内訳は", "2032-04-14までの未確認の内訳と予算変更"} {
		if _, ok := empty.follow(s, q); ok {
			t.Fatal(q)
		}
	}
	r, ok := empty.follow(s, "１月１０日までの未確認の内訳は")
	if !ok || r.ReaskQuestion != "" || !strings.Contains(r.Text, "年月日") {
		t.Fatal(r)
	}
	c := balanceContext{Ends: []string{"2032-01-10", "2033-01-10"}, Choosing: true, Expenses: true}
	r, ok = c.follow(s, "2032-01-10までの未確認の内訳は")
	if !ok || len(r.Funding) != 0 || r.ReaskQuestion != "2032-01-10までの未確認の内訳は？" {
		t.Fatal(r)
	}
	c.Expenses = false
	r, ok = c.follow(s, "2033-01-10までの"+expenseNeed)
	if !ok || len(r.Funding) != 1 || r.Funding[0].Through != "2033-01-10" {
		t.Fatal(r)
	}
}
