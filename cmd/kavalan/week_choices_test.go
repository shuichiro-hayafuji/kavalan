//go:build postgreschecks

package main

import (
	"encoding/json"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

func checkOwnerWeekChoices(t *testing.T, send func(string, string, int) string, route *string, restart func(string)) {
	t.Helper()
	in := application.ChoiceInput{Input: dayplan.WeekInput{Start: "2032-02-16", Title: "読書", Desired: 3, Minutes: 30, Free: 90, WeekendMorning: 60}}
	call := func(action string, status int) application.ChoiceView {
		t.Helper()
		data, e := json.Marshal(in)
		if e != nil {
			t.Fatal(e)
		}
		var v application.ChoiceView
		raw := send("week/"+action, string(data), status)
		if status == 200 && json.Unmarshal([]byte(raw), &v) != nil {
			t.Fatal(action)
		}
		return v
	}
	propose := func(count int) {
		t.Helper()
		v := call("propose", 200)
		if v.Digest == "" || v.Advice == nil || v.Advice.Suggested != count {
			t.Fatal("回数", v)
		}
		in.Revision, in.Digest = v.Revision, v.Digest
	}
	*route = "chatgpt"
	for _, name := range []string{"choices", "categories", "propose", "choose", "rule"} {
		call(name, 403)
	}
	*route = ""
	call("categories", 200)
	in.Input.Category = "未登録"
	in.Input.Cost = 1
	if v := call("propose", 200); v.Advice == nil || v.Advice.Missing == "" || v.Advice.Maximum != 0 {
		t.Fatal(v)
	}
	in.Input.Category = ""
	in.Input.Cost = 0
	propose(3)
	in.Action = "skip"
	in.Reason = "今回だけ"
	call("choose", 200)
	call("choose", 409)
	restart("web")
	history := call("choices", 200)
	if len(history.Past) != 1 || history.Past[0].Action != "skip" || history.Rule != nil {
		t.Fatal(history)
	}
	in.Input.Start = "2032-02-23"
	propose(3)
	in.Action = "edit"
	in.Count = 2
	in.Reason = "休日の朝を空ける"
	in.Rule = &dayplan.WeekRule{From: in.Input.Start, Reason: in.Reason, Limit: 3, Window: "avoid"}
	call("choose", 200)
	restart("ios")
	history = call("choices", 200)
	if len(history.Past) != 1 || history.Past[0].Count != 2 || history.Rule == nil || history.Rule.Window != "avoid" {
		t.Fatal(history)
	}
	in.Input.Start = "2032-03-01"
	propose(1)
	in.Rule.Window = "only"
	in.Rule.Reason = "休日の朝を使う"
	call("rule", 200)
	call("rule", 409)
	restart("web")
	propose(2)
	in.Rule = nil
	in.Action = "accept"
	in.Reason = ""
	in.Count = 2
	call("choose", 200)
	restart("ios")
	history = call("choices", 200)
	if len(history.Past) != 1 || history.Past[0].Action != "accept" || history.Rule == nil || history.Rule.Window != "only" {
		t.Fatal(history)
	}
	in.Input.Start = "2032-02-23"
	old := call("choices", 200)
	if len(old.Past) != 1 || old.Past[0].Shared == nil || old.Past[0].Shared.Window != "avoid" {
		t.Fatal("過去の判断を書き換えました")
	}
}
