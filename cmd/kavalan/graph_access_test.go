//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func checkGraphAccess(t *testing.T, send func(string, string, int) string, restart func(string, connections), route *string) {
	t.Helper()
	_, graph, targets := msgraph.NewDemo()
	interrupted := graph.InterruptDemo()
	access := graphAccess{graph: graph, targets: targets, scopes: []string{"Calendars.Read", "Tasks.Read", "Tasks.ReadWrite.Shared"}, taskOptions: true}
	var link *graphLink
	connect := func(device string, grant graphAccess) {
		link = newGraphLink(grant)
		restart(device, connections{graph: link})
	}
	const retryTask = `{"Key":"standalone-no-deadline","Title":"準備","Due":"","Outcome":"failed"}`
	const task = `{"Key":"standalone-no-deadline","Task":{"Title":"準備"}}`
	day := `{"Day":{"Date":"` + time.Now().UTC().AddDate(0, 0, 5).Format(time.DateOnly) + `","Free":[{"Start":480,"End":540}],"Activities":[{"Title":"準備","Minutes":30,"Priority":"medium"}]}}`
	connect("ios", access)
	pending := func(want string) {
		t.Helper()
		if got := strings.TrimSpace(send("day/pending", "{}", 200)); got != want {
			t.Fatal("pending summary", got)
		}
	}
	send("day/pending", "null", 400)
	send("day/pending", task, 400)
	const destinations = "day/destinations"
	send(destinations, `{"Scopes":["Tasks.ReadWrite"]}`, 400)
	send(destinations, "null", 400)
	send(destinations+"?id=other", "{}", 400)
	if raw := send(destinations, "{}", 200); strings.Count(raw, "読み取り可") != 2 || strings.Count(raw, "許可なし") != 2 || strings.Contains(raw, `"ID"`) {
		t.Fatal("read only inspection", raw)
	}
	send("day/calendar-access", "{}", 403)
	send("day/preview", day, 403)
	send("day/task-access", "{}", 403)
	send("day/task-retry", retryTask, 403)
	send("day/task-history", "{}", 403)
	send("day/task", task, 403)
	send("day/task-options", "{}", 403)
	access.scopes = []string{"Tasks.ReadWrite"}
	access.targets.ToDo.Eligibility = msgraph.Denied
	connect("web", access)
	send("day/task", task, 403)
	access.targets = targets
	access.targets.ToDo.ID = "wrong-list"
	connect("ios", access)
	if raw := send(destinations, "{}", 200); !strings.Contains(raw, "指定した保存先と異なります") || strings.Contains(raw, "wrong-list") {
		t.Fatal("mismatch", raw)
	}
	send("day/task-options", "{}", 403)
	send("day/task", task, 403)
	access.targets = targets
	connect("web", access)
	send("day/calendar-access", "{}", 403)
	send("day/preview", day, 403)
	if strings.TrimSpace(send("day/task-access", "{}", 200)) != "true" {
		t.Fatal("task access")
	}
	*route = "chatgpt"
	send(destinations, "{}", 403)
	send("day/task-retry", retryTask, 403)
	send("day/pending", "{}", 403)
	send("day/task-access", "{}", 403)
	send("day/task-history", "{}", 403)
	send("day/task", task, 403)
	*route = ""
	if interrupted.Tasks+interrupted.Events != 0 {
		t.Fatal("sent before consent")
	}
	receipt := strings.Replace(task, `"Title"`, `"ReceiptOnly":true,"Title"`, 1)
	checkReceipt := func(want msgraph.State) {
		t.Helper()
		var status msgraph.Status
		raw := send("day/task", receipt, 200)
		if json.Unmarshal([]byte(raw), &status) != nil || status.Outcome != want || strings.Contains(raw, "準備") {
			t.Fatal("task receipt", status)
		}
	}
	checkReceipt(msgraph.Failed)
	if interrupted.Tasks != 1 || len(interrupted.Remaining()) != 0 {
		t.Fatal("provider refusal")
	}
	connect("ios", access)
	pending(`{"Plans":0,"Tasks":1}`)
	const lookup = `{"Key":"standalone-no-deadline"}`
	send("day/task-history", task, 400)
	send("day/task-history", lookup, 409)
	if !strings.Contains(send("day/task-history", "{}", 200), `"Outcome":"failed"`) || interrupted.Tasks != 1 {
		t.Fatal("history resubmitted failed task")
	}
	send("day/task", strings.Replace(task, "準備", "変更", 1), 409)
	send("day/task-retry", task, 400)
	send("day/task-retry", strings.Replace(retryTask, "準備", "変更", 1), 409)
	send("day/task-retry", strings.Replace(retryTask, "failed", "unknown", 1), 409)
	interrupted.FailNextOptions = true
	for range 2 {
		if raw := send("day/task-retry", retryTask, 200); !strings.Contains(raw, `"Outcome":"confirmed"`) {
			t.Fatal("same request retry")
		}
	}
	checkReceipt(msgraph.Confirmed)
	checkReceipt(msgraph.Confirmed)
	if !interrupted.FailNextOptions || interrupted.Tasks != 2 {
		t.Fatal("unnecessary list or write")
	}
	send("day/task", task, 503)
	if interrupted.FailNextOptions || interrupted.Tasks != 2 || len(interrupted.Remaining()) != 1 {
		t.Fatal("一覧の取得失敗時に登録結果が変わりました")
	}
	connect("web", access)
	pending(`{"Plans":0,"Tasks":0}`)
	var records []msgraph.TaskReceipt
	if json.Unmarshal([]byte(send("day/task-history", lookup, 200)), &records) != nil || len(records) != 1 || records[0].Outcome != msgraph.Confirmed || records[0].Title != "準備" {
		t.Fatal("history after restart")
	}
	saved := send("day/task", task, 200)
	if saved != send("day/task", task, 200) || saved != send("day/task-options", "{}", 200) || !strings.Contains(saved, "準備") || interrupted.Tasks != 2 {
		t.Fatal("task replay")
	}
	tasks := interrupted.Remaining()
	if len(tasks) != 1 || tasks[0].Due != "" || tasks[0].Title != "準備" {
		t.Fatal("unexpected task")
	}
	access.scopes = []string{"Calendars.ReadWrite"}
	connect("ios", access)
	send("day/task-options", "{}", 403)
	if strings.TrimSpace(send("day/calendar-access", "{}", 200)) != "true" {
		t.Fatal("calendar access")
	}
	*route = "chatgpt"
	send("day/calendar-access", "{}", 403)
	*route = ""
	send("day/preview", strings.Replace(day, `"End":540`, `"End":470`, 1), 422)
	var draft struct {
		Key     string
		Preview msgraph.Preview
	}
	if json.Unmarshal([]byte(send("day/preview", day, 200)), &draft) != nil || draft.Preview.Digest == "" {
		t.Fatal("calendar draft")
	}
	body := `{"Key":"` + draft.Key + `","Digest":"` + draft.Preview.Digest + `"}`
	// サーバーを再起動せずに切断、読み取りのみ、同じ保存先への再連携を順に試す。
	link.disconnect()
	send("day/confirm", body, 404)
	send("day/history", "{}", 200)
	readOnly := access
	readOnly.scopes = []string{"Calendars.Read"}
	if !link.reconnect(t.Context(), "fixture", graph, readOnly.scopes) {
		t.Fatal("read only")
	}
	readOnly.scopes[0] = "Calendars.ReadWrite"
	send("day/confirm", body, 403)
	if !link.reconnect(t.Context(), "fixture", graph, access.scopes) {
		t.Fatal("calendar link")
	}
	send("day/confirm", body, 409)
	if interrupted.Events != 0 {
		t.Fatal("old draft submitted after relink")
	}
	if json.Unmarshal([]byte(send("day/preview", day, 200)), &draft) != nil || draft.Preview.Digest == "" {
		t.Fatal("new draft")
	}
	body = `{"Key":"` + draft.Key + `","Digest":"` + draft.Preview.Digest + `"}`
	send("day/confirm", strings.Replace(body, draft.Preview.Digest, "invalid", 1), 409)
	if interrupted.Events != 0 {
		t.Fatal("early calendar write")
	}
	inspect := func(path string, want msgraph.State) {
		t.Helper()
		var days map[string]msgraph.DayStatus
		if json.Unmarshal([]byte(send(path, body, 200)), &days) != nil {
			t.Fatal("day history")
		}
		writes := days[draft.Key].Events.Writes
		if len(writes) != 1 || writes[0].Outcome != want || interrupted.Events != 1 {
			t.Fatal("calendar reconciliation", writes, interrupted.Events)
		}
	}
	inspect("day/confirm", msgraph.Unknown)
	// 登録先が未接続でも本人の履歴だけを扱い、結果不明の予定は再送しない。
	restart("web", connections{})
	pending(`{"Plans":1,"Tasks":0}`)
	id := draft.Preview.Review.Events[0].ID
	mark := `{"Key":"` + draft.Key + `","ID":"` + id + `","Missed":true}`
	*route = "chatgpt"
	send("day/history", "{}", 403)
	send("day/missed", mark, 403)
	*route = ""
	send("day/check", body, 404)
	send("day/resume", body, 404)
	send("day/confirm", body, 404)
	send("day/missed", mark, 200)
	restart("ios", connections{})
	var stored map[string]msgraph.DayStatus
	if json.Unmarshal([]byte(send("day/history", "{}", 200)), &stored) != nil {
		t.Fatal("stored history")
	}
	state := stored[draft.Key]
	if len(state.Missed) != 1 || state.Missed[0] != id || len(state.Events.Writes) != 1 || state.Events.Writes[0].Outcome != msgraph.Unknown || interrupted.Events != 1 {
		t.Fatal("offline history changed delivery")
	}
	send("day/missed", strings.Replace(mark, "true}", "false}", 1), 200)
	changed := access
	changed.targets.Calendar.ID = "other"
	connect("web", changed)
	send("day/check", body, 409)
	send("day/resume", body, 409)
	connect("web", access)
	*route = "chatgpt"
	send("day/check", body, 403)
	*route = ""
	send("day/check", strings.TrimSuffix(body, "}")+`,"DeleteIDs":["other"]}`, 400)
	send("day/check", strings.Replace(body, draft.Preview.Digest, "other", 1), 409)
	inspect("day/check", msgraph.Confirmed)
	inspect("day/check", msgraph.Confirmed)
	inspect("day/resume", msgraph.Confirmed)
	inspect("day/resume", msgraph.Confirmed)
	pending(`{"Plans":0,"Tasks":0}`)
	if interrupted.Deletes != 0 || len(interrupted.Remaining()) != 1 {
		t.Fatal("changed unrelated task")
	}
}
