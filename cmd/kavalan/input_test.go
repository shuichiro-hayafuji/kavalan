//go:build postgreschecks

package main

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkOwnerIntake(t *testing.T, send func(string, string, int) string, reconnect func()) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	decode := func(s string, v any) {
		t.Helper()
		if e := json.Unmarshal([]byte(s), v); e != nil {
			t.Fatal(e)
		}
	}
	snapshot := func() consult.Overview {
		t.Helper()
		var v consult.Overview
		decode(send("cashflow", "", 200), &v)
		return v
	}
	suggest := func(q string) consult.RowReview {
		t.Helper()
		var s consult.Suggested
		decode(send("facts/suggest", encode(map[string]string{"Text": q}), 200), &s)
		if len(s.Rows) != 1 || s.Rows[0].Candidate.Select || s.Rows[0].Candidate.Evidence.Source != "本人の説明" {
			t.Fatal("suggestion", q)
		}
		return s.Rows[0]
	}
	review := func(version string, rows ...consult.Candidate) consult.Review {
		t.Helper()
		var r consult.Review
		decode(send("facts/review", encode(consult.Intake{Version: version, Rows: rows}), 200), &r)
		if r.ID == "" || r.Version != version || r.BeforeBalance.AsOf == "" {
			t.Fatal("review")
		}
		return r
	}
	discard := func(id string) { t.Helper(); send("facts/discard", encode(map[string]string{"ID": id}), 200) }
	before := snapshot()
	unknown := 0
	for _, row := range before.Entries {
		if row.Date == "2032-04-19" && row.Category == "請求" && row.Yen == nil && row.Confidence == "unknown" {
			unknown++
		}
	}
	if unknown != 1 {
		t.Fatal("unconfirmed")
	}
	a := suggest("2月18日に交通費を700円支払い").Candidate
	b := suggest("2月19日に会費を800円支払い").Candidate
	a.Select = true
	r := review(before.Version, a, b)
	if len(r.Rows) != 2 || r.Rows[0].Status != "new" || r.Rows[0].Candidate.Fact.Confidence != "estimated" || encode(snapshot()) != encode(before) {
		t.Fatal("preview")
	}
	confirm := encode(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "intake-selection"})
	var result consult.Imported
	saved := send("facts/confirm", confirm, 200)
	decode(saved, &result)
	after := snapshot()
	if result.Count != 1 || len(after.Entries) != len(before.Entries)+1 || after.Required.Days[6].Closing != before.Required.Days[6].Closing-700 {
		t.Fatal("selection")
	}
	reconnect()
	if send("facts/confirm", confirm, 200) != saved || encode(snapshot()) != encode(after) {
		t.Fatal("replay")
	}
	change := suggest("2月18日の交通費の引落を翌月10日に変更")
	if change.Before == nil || change.Before.Date != "2032-02-18" || change.Candidate.Fact.Date != "2032-03-10" || change.Candidate.Fact.ID != a.Fact.ID {
		t.Fatal("move")
	}
	c := change.Candidate
	c.Select = true
	c.Fact.Date = "2032-03-11"
	moved := review(after.Version, c)
	// うるう年の2月13日を起点に、変更前の支払日翌日、3月10日と11日を比較する。
	if moved.Rows[0].Status != "updated" ||
		moved.After.Forecast.Days[6].Closing != moved.Before.Forecast.Days[6].Closing+700 ||
		moved.After.Forecast.Days[26].Closing != moved.Before.Forecast.Days[26].Closing+700 ||
		moved.After.Forecast.Days[27].Closing != moved.Before.Forecast.Days[27].Closing {
		t.Fatal("corrected date")
	}
	discard(moved.ID)
	send("facts/confirm", encode(consult.ConfirmImport{ID: moved.ID, Version: moved.Version, OperationID: "discarded-move"}), 422)
	const history = "kind,source,id,date,merchant,amount\ncard,A,a,2031-12-14,media,7\ncard,A,b,2032-01-14,media,7\nbank,B,c,2031-12-13,media,7\nbank,B,d,2032-01-13,media,7\n"
	in := consult.MonthlyInput{Version: after.Version, CSV: history}
	var list consult.MonthlyResult
	decode(send("facts/monthly", encode(in), 200), &list)
	if len(list.Candidates) != 2 || encode(snapshot()) != encode(after) {
		t.Fatal("monthly candidates")
	}
	bank, card := list.Candidates[0], list.Candidates[1]
	if bank.Kind != "bank" || card.Kind != "card" || len(card.History) != 2 || len(bank.History) != 2 {
		t.Fatal("sources")
	}
	req := consult.MonthlyReview{MonthlyInput: in, Choices: []consult.MonthlyChoice{{Key: bank.Key, Choice: "once"}, {Key: card.Key, Choice: "continue", First: card.First, Category: "media", Amount: 7, PaymentDay: 15}}}
	var m consult.ScheduleReview
	decode(send("facts/monthly/review", encode(req), 200), &m)
	if m.ID == "" || len(m.Schedule.Lines) != 6 {
		t.Fatal("choice")
	}
	for i, line := range m.Schedule.Lines {
		if line.Card != "A" || line.Payment != fmt.Sprintf("2032-%02d-15", i+2) || line.Yen != -7 {
			t.Fatal("monthly", i)
		}
	}
	discard(m.ID)
	if encode(snapshot()) != encode(after) {
		t.Fatal("discard")
	}
}
