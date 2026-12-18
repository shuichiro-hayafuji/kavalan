//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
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
	if changed := call("rule", 200); changed.Revision != in.Revision+1 {
		t.Fatal("変更後の版", changed)
	}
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
	in.Revision = old.Revision
	in.Rule = nil
	removed := call("rule", 200)
	call("rule", 409)
	restart("web")
	past := call("choices", 200)
	if past.Revision != removed.Revision || past.Rule != nil || len(past.Past) != 1 || past.Past[0].Shared == nil || past.Past[0].Shared.Window != "avoid" || past.Past[0].Reason != "休日の朝を空ける" {
		t.Fatal("解除した方針と選択時の理由", past)
	}
	checkActivityPreferences(t, send, route, restart)
}

func checkActivityPreferences(t *testing.T, send func(string, string, int) string, route *string, restart func(string)) {
	t.Helper()
	const trialDay = `{"Day":{"Date":"2032-03-01","Free":[{"Start":540,"End":660}],"Activities":[{"Title":"散歩","Minutes":30,"Priority":"medium"}]}}`
	const read = "day/preferences"
	const save = "day/save-preferences"
	const pause = `{"Preferences":{"Revision":0,"Rules":[{"Title":"散歩","Start":"2032-03-01","End":"2032-03-06","Mode":"pause"}]}}`
	*route = "chatgpt"
	send(read, "{}", 403)
	send("day/trial", trialDay, 403)
	send(save, pause, 403)
	*route = ""
	send(save, `{"Preferences":{"Revision":0,"Rules":[{"Title":"散歩","Start":"2032-03-01","Mode":"high"}]}}`, 422)
	send(save, `{"Task":{"Title":"禁止"}}`, 400)
	send(save, "{}", 400)
	initial := send("day/trial", trialDay, 200)
	send("day/trial", `{"Task":{}}`, 400)
	send("day/trial", `{"DeleteIDs":["bad"]}`, 400)
	send("day/calendar-access", "{}", 404)
	send("day/confirm", "{}", 404)
	send("day/resume", "{}", 404)
	send("day/task", "{}", 404)
	if !strings.Contains(send("day/destinations", "{}", 200), `"Configured":false`) {
		t.Fatal("unexpected connection")
	}
	saved := send(save, pause, 200)
	send("day/trial", trialDay, 412)
	restart("web")
	if saved != send(read, "{}", 200) {
		t.Fatal("保存した方針が異なります")
	}
	send(save, pause, 409)
	trial := func(date string, want int) {
		var v application.ChoiceView
		raw := send("week/propose", `{"Input":{"Start":"`+date+`","Title":"散歩","Minutes":30,"Desired":3,"Free":90}}`, 200)
		if json.Unmarshal([]byte(raw), &v) != nil || v.Advice == nil || v.Advice.Suggested != want {
			t.Fatal(v)
		}
	}
	trial("2032-03-01", 1)
	trial("2032-03-08", 3)
	cleared := send(save, `{"Preferences":{"Revision":1,"Rules":[]}}`, 200)
	restart("ios")
	if cleared != send(read, "{}", 200) {
		t.Fatal("解除した方針が異なります")
	}
	trial("2032-03-01", 3)
	if initial != send("day/trial", trialDay, 200) {
		t.Fatal("休止を解除した後の試算が異なります")
	}
}
