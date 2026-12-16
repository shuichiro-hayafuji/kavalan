//go:build postgreschecks

package main

import (
	"encoding/json"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// checkPayOccurrence は一回分の変更を別端末で確認し、再送後の全日を比較する。
func checkPayOccurrence(t *testing.T, send func(string, string, int) string, ios, web func()) {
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
	web()
	before := snapshot()
	series := consult.Series{ID: "fixture-income", Category: "給与", First: "2032-04-15", Last: "2032-06-15", Every: 1, Yen: 600}
	initial := preview(consult.ScheduleInput{Version: before.Version, Rules: []consult.Series{series}})
	if len(initial.Changes) != 3 || encode(before) != encode(snapshot()) {
		t.Fatal("継続入金の確認")
	}
	send("facts/confirm", confirm(initial, "series-net"), 200)
	ios()
	current := snapshot()
	var g consult.Groups
	decode(send("facts/lines", encode(map[string]string{"Text": "5月15日に給与は額面900円、手取り550円"}), 200), &g)
	if len(g.Groups) != 1 || len(g.Groups[0].Recurring) != 1 {
		t.Fatal(g)
	}
	c := g.Groups[0].Recurring[0]
	if c.Key != "fixture-income/2032-05" || c.Payment != "2032-05-15" || c.Before != 600 || c.Amount != 550 {
		t.Fatal(c)
	}
	change := consult.ScheduleInput{Version: current.Version, Single: &consult.SinglePayment{Key: c.Key, Payment: c.Payment, Amount: c.Amount}}
	r := preview(change)
	if len(r.Changes) != 1 || r.Single == nil || r.Single.Before.Yen != 600 || r.Single.After.Yen != 550 || encode(snapshot()) != encode(current) {
		t.Fatal("訂正前後")
	}
	send("facts/discard", encode(map[string]string{"ID": r.ID}), 200)
	if encode(snapshot()) != encode(current) {
		t.Fatal("破棄後の変更")
	}
	op := confirm(preview(change), "single-net")
	result := send("facts/confirm", op, 200)
	updated := snapshot()
	web()
	if send("facts/confirm", op, 200) != result {
		t.Fatal("訂正の再送")
	}
	send("facts/schedule", encode(change), 409)
	if encode(snapshot()) != encode(updated) {
		t.Fatal("再接続後の差異")
	}
	for i, state := range []consult.Overview{current, updated} {
		if len(state.Entries) != len(before.Entries)+3 || len(state.Required.Days) != len(before.Required.Days) {
			t.Fatal("件数")
		}
		amounts := map[string]int64{"2032-04-15": 600, "2032-05-15": 600, "2032-06-15": 600}
		if i == 1 {
			amounts[c.Payment] = c.Amount
		}
		seen := map[string]bool{}
		for _, entry := range state.Entries {
			if entry.Category != series.Category {
				continue
			}
			if seen[entry.Date] || entry.Yen == nil || amounts[entry.Date] != *entry.Yen {
				t.Fatal("入金日の重複または金額の不一致", entry)
			}
			seen[entry.Date] = true
		}
		if len(seen) != len(amounts) {
			t.Fatal("入金日の件数", seen)
		}
		var delta int64
		for j, d := range state.Required.Days {
			delta += amounts[d.Date]
			delete(amounts, d.Date)
			if d.Closing != before.Required.Days[j].Closing+delta {
				t.Fatal(i, d.Date, d.Closing, delta)
			}
		}
		if len(amounts) != 0 {
			t.Fatal("確認できなかった入金日", amounts)
		}
	}
}
