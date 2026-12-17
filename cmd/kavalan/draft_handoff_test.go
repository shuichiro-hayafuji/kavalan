//go:build postgreschecks

package main

import (
	"encoding/json"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func checkDraftHandoff(t *testing.T, send func(string, string, int) string, restart func(), login func(string, string, int), client *string) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		data, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(data)
	}
	decode := func(data string, v any) {
		t.Helper()
		if e := json.Unmarshal([]byte(data), v); e != nil {
			t.Fatal(e)
		}
	}
	connect := func() {
		restart()
		*client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
		*client = "web"
		login(fixture.Subject, fixture.WebClient, 204)
	}
	connect()
	before := send("cashflow", "", 200)
	history := send("day/history", "{}", 200)
	const date = "2032-04-19"
	const title = "fixture-activity"
	const day = `{"Day":{"Date":"2032-04-19","Free":[{"Start":480,"End":540}],"Activities":[{"Title":"fixture-activity","Minutes":30,"Priority":"medium"}]}}`
	var draft struct {
		Key     string
		Preview msgraph.Preview
	}
	preview := func() string {
		t.Helper()
		decode(send("day/preview", day, 200), &draft)
		events := draft.Preview.Review.Events
		if len(events) != 1 {
			t.Fatal("events")
		}
		amount := int64(2)
		return encode(map[string]any{"Key": draft.Key, "Digest": draft.Preview.Digest, "Costs": []dayplan.Cost{{ID: events[0].ID, Category: "交際費", Yen: &amount}}})
	}
	first := preview()
	var costs []dayplan.Assessment
	decode(send("day/compare", first, 200), &costs)
	if len(costs) != 1 || costs[0].Category != "交際費" {
		t.Fatal("comparison")
	}
	*client = "ios"
	var prefs dayplan.Preferences
	decode(send("day/preferences", "{}", 200), &prefs)
	rule := dayplan.Preference{Title: title, Start: date, End: date, Mode: dayplan.Low}
	prefs.Rules = append(prefs.Rules, rule)
	send("day/save-preferences", encode(map[string]any{"Preferences": prefs}), 200)
	*client = "web"
	for _, path := range []string{"categories", "compare", "confirm"} {
		send("day/"+path, first, 409)
	}
	if send("day/history", "{}", 200) != history {
		t.Fatal("early write")
	}
	updated := preview()
	if len(draft.Preview.Applied) != 1 || draft.Preview.Applied[0] != rule || draft.Preview.Review.Events[0].Priority != dayplan.Low {
		t.Fatal("rule")
	}
	send("day/compare", updated, 200)
	choice := encode(map[string]string{"Key": draft.Key, "Digest": draft.Preview.Digest})
	saved := send("day/confirm", choice, 200)
	var days map[string]msgraph.DayStatus
	decode(saved, &days)
	if d := days[draft.Key]; len(d.Events.Writes) != 1 || d.Events.Writes[0].Outcome != msgraph.Confirmed {
		t.Fatal("confirmation")
	}
	connect()
	*client = "ios"
	if send("day/resume", choice, 200) != saved || send("day/history", "{}", 200) != saved || send("cashflow", "", 200) != before {
		t.Fatal("replay")
	}
}
