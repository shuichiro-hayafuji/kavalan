//go:build postgreschecks

package main

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkPaydayHandoff(t *testing.T, send func(string, string, int) string, connect func(string)) {
	t.Helper()
	encode, decode := handoffJSON(t)
	flow := func() consult.Overview {
		t.Helper()
		var o consult.Overview
		decode(send("cashflow", "", 200), &o)
		return o
	}
	candidate := func(id, category, date string, n int64) consult.Candidate {
		return consult.Candidate{Select: true, Fact: consult.Fact{ID: id, Category: category, Date: date, Confidence: "estimated", Yen: &n}, Evidence: consult.Evidence{Source: "fixture"}}
	}
	save := func(op string, body string) {
		t.Helper()
		var review consult.Review
		decode(send("facts/review", body, 200), &review)
		send("facts/confirm", encode(consult.ConfirmImport{Version: review.Version, ID: review.ID, OperationID: op}), 200)
	}
	connect("web")
	initial := flow()
	days := initial.Required.Days
	if len(days) < 4 {
		t.Fatal("予測期間不足")
	}
	first, early, due, late := days[0].Date, days[1].Date, days[2].Date, days[3].Date
	pay := candidate("salary-shift", "給与", early, 50)
	save("salary-original", encode(consult.Intake{Version: initial.Version, Rows: []consult.Candidate{
		candidate("salary-buffer", "予備", first, 10000), pay, candidate("salary-bill", "引落", due, -10000-days[2].Closing-10),
	}}))
	connect("ios")
	before := flow()
	if before.Required.Days[2].Closing != 40 || before.RequiredAlerts.FirstClosing != nil && before.RequiredAlerts.FirstClosing.Date <= due {
		t.Fatal("変更前の不足日", before.RequiredAlerts.FirstClosing)
	}
	pay.Fact.Date = late
	body := encode(consult.Intake{Version: before.Version, Rows: []consult.Candidate{pay}})
	save("salary-shift-day", body)
	connect("web")
	after := flow()
	send("facts/review", body, 409)
	if after.RequiredAlerts.FirstClosing == nil || after.RequiredAlerts.FirstClosing.Date != due || after.RequiredAlerts.FirstClosing.Closing != -10 || after.Required.Days[3].Closing != before.Required.Days[3].Closing {
		t.Fatal("変更後の不足日", after.RequiredAlerts.FirstClosing)
	}
	if before.Impact[early].Income-after.Impact[early].Income != 50 || after.Impact[late].Income-before.Impact[late].Income != 50 {
		t.Fatal("日別の入金額")
	}
	check := func(o consult.Overview, date, previous, old string) {
		t.Helper()
		found := false
		for _, r := range o.BeforePaydays {
			if r.Payday == old {
				t.Fatal("変更前の給料日が残っている")
			}
			if r.Payday == date {
				if found || r.Date != previous || r.Required != o.Impact[date].RequiredOpening || r.Planned != o.Impact[date].PlannedOpening {
					t.Fatal(r)
				}
				found = true
			}
		}
		if !found {
			t.Fatal("給料日前の残高がない")
		}
	}
	check(before, early, first, late)
	check(after, late, due, early)
	if encode(flow()) != encode(after) {
		t.Fatal("照会で家計を変更")
	}
}
