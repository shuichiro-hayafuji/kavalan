//go:build postgreschecks

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkBudgetHandoff(t *testing.T, send func(string, string, int) string, plan *fixturePlan, ios, web func()) {
	t.Helper()
	decode := func(raw string, v any) {
		t.Helper()
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			t.Fatal(err)
		}
	}
	encode := func(v any) string {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	flow := func() consult.Overview { var o consult.Overview; decode(send("cashflow", "", 200), &o); return o }
	credit := int64(80)
	row := consult.Candidate{Select: true, Evidence: consult.Evidence{Source: "fixture"}, Fact: consult.Fact{ID: "temporary-credit", Category: "手当", Date: "2032-04-17", Confidence: "estimated", Yen: &credit}}
	var review consult.Review
	decode(send("facts/review", encode(consult.Intake{Version: flow().Version, Rows: []consult.Candidate{row}}), 200), &review)
	send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "setup-credit"}), 200)
	facts := func(o consult.Overview) []consult.CashEntry {
		var rows []consult.CashEntry
		for _, entry := range o.Entries {
			if !entry.Budget {
				rows = append(rows, entry)
			}
		}
		return rows
	}
	initial := flow()
	var thread struct{ ThreadID string }
	var revision uint64
	ask := func(q string) consult.Reply {
		t.Helper()
		var r consult.Reply
		decode(send("consult/chat", encode(map[string]any{"Question": q, "ThreadID": thread.ThreadID, "Revision": revision}), 200), &r)
		revision++
		if r.Revision != revision {
			t.Fatal("turn", r.Revision)
		}
		return r
	}
	start := func(turn consult.Turn) string {
		if len(turn.Previous) > 0 {
			t.Fatal("新しい相談に以前の試算が含まれています")
		}
		if len(turn.History) > 0 {
			return `{"Answer":"まだ反映していません。"}`
		}
		return `{"NewBudgetPreview":{"Version":"` + turn.Version + `","Rows":[{"Category":"食費","Start":"2032-04-15","Mode":"rate","Yen":10},{"Category":"日用品","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-15","Yen":50},{"Category":"交際費","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-19","Yen":90}]}}`
	}
	defer func() { plan.answer = nil }()
	const earliest = "この案で見込み入金を除いて、副業の最短入金日は4月25日"
	for _, condition := range []string{"", earliest, "この案で4月17日の手当を5月14日に延期"} {
		if condition != "" {
			ios()
		}
		decode(send("threads", "{}", 200), &thread)
		revision = 0
		plan.answer = start
		first := ask("4月15日から3費目で試算")
		if len(first.Proposals) != 1 {
			t.Fatal(first.Text)
		}
		plan.answer = func(consult.Turn) string { t.Fatal("lost budget context"); return "" }
		if condition != "" {
			trial := ask(condition)
			if len(trial.Funding) != 1 {
				t.Fatal(trial.Text)
			}
		}
		hold := ask("食費を維持して、60円なら？")
		if len(hold.Proposals) != 0 || !strings.Contains(hold.Text, "費目") {
			t.Fatal(hold.Text)
		}
		web()
		if !reflect.DeepEqual(initial, flow()) {
			t.Fatal("trial changed ledger")
		}
		refined := ask("交際費です")
		if len(refined.Proposals) != 1 {
			t.Fatal(refined.Text)
		}
		choice := consult.Choice{ThreadID: thread.ThreadID, Version: initial.Version, Revision: first.Revision, Number: 1, OperationID: "previous-budget"}
		send("confirm", encode(choice), 409)
		if !reflect.DeepEqual(initial, flow()) {
			t.Fatal("stale confirmation")
		}
		switch condition {
		case "":
			if len(refined.Funding) != 1 || refined.Funding[0].ExcludeEstimatedIncome || len(refined.Funding[0].Delays) > 0 {
				t.Fatal(refined.Text)
			}
			continue
		case earliest:
			if len(refined.Funding) != 1 || refined.Funding[0].AvailableFrom != "2032-04-25" || !refined.Funding[0].ExcludeEstimatedIncome || refined.Funding[0].ExcludedCount != 1 {
				t.Fatal(refined.Text)
			}
			continue
		default:
			if len(refined.Funding) != 1 || len(refined.Funding[0].Delays) != 1 || refined.Funding[0].Delays[0].Date != "2032-05-14" || refined.Funding[0].ExcludeEstimatedIncome || refined.Funding[0].AvailableFrom != "" {
				t.Fatal(refined.Text)
			}
		}
		choice.Revision = refined.Revision
		choice.OperationID = "chosen-budget"
		var adopted consult.Adoption
		decode(send("confirm", encode(choice), 200), &adopted)
		after := flow()
		if !reflect.DeepEqual(facts(initial), facts(after)) || !reflect.DeepEqual(initial.EstimatedIncome, after.EstimatedIncome) {
			t.Fatal("予算以外の入出金が変わりました")
		}
		if after.Version == initial.Version || after.Version != adopted.Version || !reflect.DeepEqual(initial.Required, after.Required) || !reflect.DeepEqual(initial.Balance, after.Balance) || !reflect.DeepEqual(refined.Proposals[0].Result.Proposed.Forecast, after.Planned) {
			t.Fatal("unexpected change")
		}
		want := map[string]int64{"食費": 300, "日用品": 50, "交際費": 60}
		for _, b := range after.Budgets {
			if b.Start == "2032-04-15" && b.End == "2032-05-14" && b.Limit == want[b.Category] {
				delete(want, b.Category)
			}
		}
		if len(want) != 0 || len(after.Budgets) != len(initial.Budgets)+3 {
			t.Fatal(after.Budgets)
		}
		web()
		send("confirm", encode(choice), 200)
		if !reflect.DeepEqual(after, flow()) {
			t.Fatal("adopted twice")
		}
	}
}
