//go:build postgreschecks

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkOwnerIntake(t *testing.T, send func(string, string, int) string, reconnect, web func()) {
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

	// 同じ支払元からのまとめ請求を分割し、銀行側を重ねて計上しない。
	req.Choices[1].Parts = []consult.MonthlyPart{{Category: "audio", Amount: 2}, {Category: "video", Amount: 4}}
	send("facts/monthly/review", encode(req), 422)
	req.Choices[1].Parts[1].Amount = 5
	var split consult.ScheduleReview
	decode(send("facts/monthly/review", encode(req), 200), &split)
	if split.ID == "" || len(split.Schedule.Lines) != 12 || encode(snapshot()) != encode(after) {
		t.Fatal("まとめ請求の確認")
	}
	byDay := map[string]int64{}
	for _, line := range split.Schedule.Lines {
		if line.Card != "A" || line.Yen != map[string]int64{"audio": -2, "video": -5}[line.Category] {
			t.Fatal(line)
		}
		byDay[line.Payment] += line.Yen
	}
	for i := 2; i <= 7; i++ {
		if byDay[fmt.Sprintf("2032-%02d-15", i)] != -7 {
			t.Fatal(byDay)
		}
	}
	op := encode(consult.ConfirmImport{ID: split.ID, Version: split.Version, OperationID: "monthly-split"})
	response := send("facts/confirm", op, 200)
	accepted := snapshot()
	var total int64
	for i, d := range accepted.Required.Days {
		total += byDay[d.Date]
		if d.Closing != after.Required.Days[i].Closing+total {
			t.Fatal(d.Date, d.Closing, total)
		}
	}
	// 最終回の7月15日は予測終了日の翌日。予定には残し、期間内残高からは引かない。
	last := accepted.Required.Days[len(accepted.Required.Days)-1].Date
	if last != "2032-07-14" || total != -35 || total+byDay["2032-07-15"] != -42 {
		t.Fatal(last, total, byDay)
	}
	web()
	if send("facts/confirm", op, 200) != response || encode(snapshot()) != encode(accepted) {
		t.Fatal("再送で引落予定が変わりました")
	}
	req.Version = accepted.Version
	var again consult.MonthlyResult
	decode(send("facts/monthly", encode(req.MonthlyInput), 200), &again)
	if len(again.Candidates) != 2 || again.Candidates[0].Previous != "once" || again.Candidates[1].Previous != "continue" {
		t.Fatal("前回の選択")
	}
	matches := again.Candidates[1].Matches
	if len(matches) != 2 || !strings.Contains(strings.Join(matches, " "), "audio") || !strings.Contains(strings.Join(matches, " "), "video") {
		t.Fatal(matches)
	}
	send("facts/monthly/review", encode(req), 422)
	if encode(snapshot()) != encode(accepted) {
		t.Fatal("再照合で予定が変わりました")
	}

	// 確認前の単発・継続候補は台帳と日別残高を変えない。
	requestPay := func(q string) consult.Groups {
		t.Helper()
		var g consult.Groups
		decode(send("facts/lines", encode(map[string]string{"Text": q}), 200), &g)
		return g
	}
	var monthly, grossOnly struct {
		Category, First, Last, Question string
		Yen                             int64
		Every                           int
	}
	decode(send("facts/recurring-input", encode(map[string]string{"Text": "給与は2032年4月15日から2032年6月15日まで毎月額面900円", "Version": accepted.Version}), 200), &grossOnly)
	if grossOnly.Question == "" || grossOnly.Yen != 0 {
		t.Fatal(grossOnly)
	}
	decode(send("facts/recurring-input", encode(map[string]string{"Text": "給与は2032年4月15日から2032年6月15日まで毎月額面900円、手取り６００円", "Version": accepted.Version}), 200), &monthly)
	if monthly.Question != "" || monthly.Category != "給与" || monthly.Yen != 600 || monthly.First != "2032-04-15" || monthly.Last != "2032-06-15" || monthly.Every != 1 {
		t.Fatal(monthly)
	}
	g := requestPay("3月18日に賞与は額面900円\n\n3月18日に賞与は額面900円、手取り６００円")
	if len(g.Groups) != 2 || len(g.Groups[0].Choices) != 0 || g.Groups[0].Problem == "" || g.Groups[1].Line != 3 || len(g.Groups[1].Choices) != 1 {
		t.Fatal(g)
	}
	pay := g.Groups[1].Choices[0].Candidate
	if pay.Select || pay.Fact.Yen == nil || *pay.Fact.Yen != 600 || pay.Fact.Date != "2032-03-18" || encode(snapshot()) != encode(accepted) {
		t.Fatal(pay)
	}
	pay.Select = true
	discard(review(accepted.Version, pay).ID)
	if encode(snapshot()) != encode(accepted) {
		t.Fatal("破棄後の入金")
	}
	savePay := func(version, key string, candidate consult.Candidate, other func()) consult.Overview {
		t.Helper()
		candidate.Select = true
		r := review(version, candidate)
		body := encode(consult.ConfirmImport{ID: r.ID, Version: version, OperationID: key})
		first := send("facts/confirm", body, 200)
		current := snapshot()
		other()
		if encode(snapshot()) != encode(current) || send("facts/confirm", body, 200) != first || encode(snapshot()) != encode(current) {
			t.Fatal(key)
		}
		return current
	}
	paid := savePay(accepted.Version, "fixture-net", pay, reconnect)
	correction := requestPay("3月18日の賞与は3月19日に手取り550円で確定")
	if len(correction.Groups) != 1 || len(correction.Groups[0].Choices) != 1 {
		t.Fatal(correction)
	}
	choice := correction.Groups[0].Choices[0]
	if choice.Before == nil || choice.Before.ID != pay.Fact.ID || choice.Candidate.Fact.ID != pay.Fact.ID || choice.Candidate.Select || choice.Candidate.Fact.Confidence != "confirmed" {
		t.Fatal(choice)
	}
	corrected := savePay(paid.Version, "fixture-correct-net", choice.Candidate, web)
	for _, state := range []struct {
		v      consult.Overview
		day    string
		amount int64
	}{{paid, "2032-03-18", 600}, {corrected, "2032-03-19", 550}} {
		if len(state.v.Entries) != len(accepted.Entries)+1 || len(state.v.Required.Days) != len(accepted.Required.Days) {
			t.Fatal("入金の件数")
		}
		var matches int
		for _, row := range state.v.Entries {
			if row.Category == "賞与" {
				matches++
				if row.Yen == nil || *row.Yen != state.amount || row.Date != state.day {
					t.Fatal(row)
				}
			}
		}
		if matches != 1 {
			t.Fatal(matches)
		}
		for i, d := range state.v.Required.Days {
			want := accepted.Required.Days[i].Closing
			if d.Date >= state.day {
				want += state.amount
			}
			if d.Closing != want {
				t.Fatal(d.Date, d.Closing, want)
			}
		}
	}
}
