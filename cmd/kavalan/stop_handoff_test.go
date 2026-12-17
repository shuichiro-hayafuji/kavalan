//go:build postgreschecks

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// checkStopHandoff は解約を試算した相談だけで条件を引き継ぐ。
func checkStopHandoff(t *testing.T, send func(string, string, int) string, ios, web func()) {
	t.Helper()
	encode := func(x any) string {
		t.Helper()
		b, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	decode := func(raw string, dest any) {
		t.Helper()
		if e := json.Unmarshal([]byte(raw), dest); e != nil {
			t.Fatal(e)
		}
	}
	snapshot := func() consult.Overview {
		t.Helper()
		var s consult.Overview
		decode(send("cashflow", "", 200), &s)
		return s
	}
	preview := func(in consult.ScheduleInput) consult.ScheduleReview {
		t.Helper()
		var r consult.ScheduleReview
		decode(send("facts/schedule", encode(in), 200), &r)
		if r.ID == "" || r.Version != in.Version {
			t.Fatal("確認対象が不明です")
		}
		return r
	}
	confirm := func(r consult.ScheduleReview, key string) string {
		return encode(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: key})
	}

	ios()
	rule := consult.Series{ID: "sample-video", Category: "動画", First: "2032-04-21", Every: 1, Yen: -5}
	review := preview(consult.ScheduleInput{Version: snapshot().Version, Rules: []consult.Series{rule}})
	send("facts/confirm", confirm(review, "stop-fixture"), 200)
	before := send("cashflow", "", 200)
	schedule := send("schedule", "", 200)
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	ask := func(turn int, question string) consult.Reply {
		t.Helper()
		var r consult.Reply
		decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Revision": turn, "Question": question}), 200), &r)
		if r.Revision != uint64(turn+1) || len(r.Proposals) > 0 || !r.LocalPreview {
			t.Fatal(r.Text)
		}
		return r
	}
	const food = "解約後の食費の日額は？"
	first := ask(0, "動画を今月末で解約したら？")
	if !slices.Contains(first.SpendingChoices, food) {
		t.Fatal(first.Text)
	}
	web()
	room := ask(1, food)
	if len(room.Rooms) != 1 || !room.Rooms[0].Draft {
		t.Fatal(room.Text)
	}
	ios()
	noIncome := ask(2, "見込み入金を除くと？")
	if len(noIncome.Rooms) != 1 || !noIncome.Rooms[0].Simulation.ExcludeEstimatedIncome {
		t.Fatal(noIncome.Text)
	}
	web()
	if back := ask(3, "見込み入金を含めると？"); encode(back.Rooms) != encode(room.Rooms) {
		t.Fatal(back.Text)
	}
	// 予算を比べた後で端末を替えても、提示した変更案そのものは復元しない。
	if trial := ask(4, "解約後の2032-04-15の日用品に3円確保"); !strings.Contains(trial.Text, "日用品にこれから3円") {
		t.Fatal(trial.Text)
	}
	ios()
	if trial := ask(5, "4円なら？"); !strings.Contains(trial.Text, "日用品にこれから4円") || !strings.Contains(trial.Text, "動画") {
		t.Fatal(trial.Text)
	}
	web()
	if trial := ask(6, "見込み入金を除くと？"); !strings.Contains(trial.Text, "見込み入金を除外") || !strings.Contains(trial.Text, "日用品にこれから4円") {
		t.Fatal(trial.Text)
	}
	var comparison consult.Reply
	decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Revision": 7, "Question": "この配分で予算を比較"}), 200), &comparison)
	if len(comparison.Proposals) != 1 || comparison.Revision != 8 || !strings.Contains(comparison.Text, "登録済みの入出金") {
		t.Fatal(comparison.Text)
	}
	choice := encode(consult.Choice{ThreadID: thread.ThreadID, Revision: 8, Number: 1, Version: first.Version, OperationID: "old-allocation"})
	ios()
	if trial := ask(8, "指定額を外して配分"); strings.Contains(trial.Text, "日用品にこれから") || !strings.Contains(trial.Text, "日用品はあと") || !strings.Contains(trial.Text, "見込み入金を除外") {
		t.Fatal(trial.Text)
	}
	send("confirm", choice, 409)
	if send("cashflow", "", 200) != before || send("schedule", "", 200) != schedule {
		t.Fatal("trial changed ledger")
	}
	var other struct{ ThreadID string }
	decode(send("threads", "{}", 200), &other)
	if other.ThreadID == thread.ThreadID {
		t.Fatal("session reused")
	}
	var fresh consult.Reply
	decode(send("consult/chat", encode(map[string]string{"ThreadID": other.ThreadID, "Question": "通常の残高"}), 200), &fresh)
	if fresh.Version != first.Version || slices.Contains(fresh.SpendingChoices, food) || strings.Contains(fresh.Text, "解約") {
		t.Fatal("trial carried over")
	}
	rule.ID = "sample-other"
	rule.Category = "定期便"
	update := preview(consult.ScheduleInput{Version: first.Version, Rules: []consult.Series{rule}})
	send("facts/confirm", confirm(update, "stop-refresh"), 200)
	send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Revision": 9, "ExpectedVersion": first.Version, "Question": food}), 409)
	updated := send("cashflow", "", 200)
	send("confirm", choice, 409)
	if send("cashflow", "", 200) != updated {
		t.Fatal("stale adoption")
	}
	if strings.TrimSpace(send("consult/sessions", "", 200)) != "[]" {
		t.Fatal("stale session")
	}
}
