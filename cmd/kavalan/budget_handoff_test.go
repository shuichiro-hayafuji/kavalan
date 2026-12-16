//go:build postgreschecks

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkBudgetHandoff(t *testing.T, send func(string, string, int) string, plan *fixturePlan, web func()) {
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
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	flow := func() consult.Overview { var o consult.Overview; decode(send("cashflow", "", 200), &o); return o }
	initial := flow()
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
	plan.answer = func(turn consult.Turn) string {
		if len(turn.History) > 0 {
			return `{"Answer":"まだ反映していません。"}`
		}
		return `{"NewBudgetPreview":{"Version":"` + turn.Version + `","Rows":[{"Category":"食費","Start":"2032-04-15","Mode":"rate","Yen":10},{"Category":"日用品","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-15","Yen":50},{"Category":"交際費","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-19","Yen":90}]}}`
	}
	defer func() { plan.answer = nil }()
	first := ask("4月15日から3費目で試算")
	if len(first.Proposals) != 1 {
		t.Fatal(first.Text)
	}
	plan.answer = func(consult.Turn) string { t.Fatal("lost budget context"); return "" }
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
	choice.Revision = refined.Revision
	choice.OperationID = "chosen-budget"
	var adopted consult.Adoption
	decode(send("confirm", encode(choice), 200), &adopted)
	after := flow()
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
