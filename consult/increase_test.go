package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func increaseSample() Snapshot {
	return Snapshot{Version: "v", Start: "2032-03-15", End: "2032-08-14", Anchor: 15, Schedule: ScheduleData{
		Rules: []Series{
			{ID: "private-rule", Category: "動画", Card: "private-card", Yen: -10, First: "2032-03-20", Every: 1, MonthsLater: 1, PaymentDay: 15, ByMonth: map[time.Month]int64{3: -31, 4: -12}},
			{ID: "b", Category: "会費", Yen: -100, First: "2032-03-18", Every: 1, ByMonth: map[time.Month]int64{5: -150, 6: -300, 7: -200}, Exceptions: map[string]Adjustment{"2032-05": {Skip: true}, "2032-06": {Yen: yen(-80)}, "2032-07": {Yen: yen(-250), Payment: "2032-08-03"}}},
			{ID: "c", Category: "給与", Yen: 200, First: "2032-03-15", Every: 1, ByMonth: map[time.Month]int64{5: 500}},
		},
		Bills: []Bill{{Card: "private-card", Payment: "2032-04-12", Amount: 999, Confirmed: true, Included: map[string]int64{"private-rule/2032-03": 10}}, {Card: "private-card", Payment: "2032-05-12", Amount: 222, Included: map[string]int64{"private-rule/2032-03": 5}}}}}
}

func TestIncreaseScope(t *testing.T) {
	s := increaseSample()
	old := clone(s)
	q := Query{"recurring_increase", s.Start, s.End, ""}
	result, e := s.Select(q)
	if e != nil || len(result.Increases.Items) != 3 {
		t.Fatal(e, result)
	}
	rows := result.Increases.Items
	if rows[0].Extra != 21 || rows[0].Regular != 10 || rows[0].Total != 31 || rows[0].Use != "2032-03-20" || !reflect.DeepEqual(rows[0].Payments, []IncreasePayment{{"2032-04-12", 10, false, false}, {"2032-04-15", 16, true, false}, {"2032-05-12", 5, true, false}}) {
		t.Fatal(rows[0])
	}
	if rows[1].Payments[0].Amount != 12 || !rows[1].Payments[0].Pending || rows[2].Extra != 150 || rows[2].Payments[0].Date != "2032-08-03" {
		t.Fatal(rows)
	}
	q.Start, q.End, q.Category = "2032-04-01", "2032-04-30", "動画"
	result, e = s.Select(q)
	if e != nil || len(result.Increases.Items) != 2 || !result.Increases.Items[0].Earlier || result.Increases.Items[0].Outside != 5 || result.Increases.Items[1].Outside != 12 {
		t.Fatal(e, result)
	}
	raw, _ := json.Marshal(result)
	for _, x := range []string{"private", "動画", "会費", "999", "2032-05-12", "2032-03-20"} {
		if strings.Contains(string(raw), x) {
			t.Fatal(string(raw))
		}
	}
	if !reflect.DeepEqual(old, s) {
		t.Fatal("照会で内容が変化")
	}
	s.ForecastStart = "2032-04-02"
	if _, e := s.Select(q); e == nil {
		t.Fatal("基準日前")
	}
}

func TestIncreaseChat(t *testing.T) {
	s := increaseSample()
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "次に増額する支出は？", nil)
	if e != nil || !r.LocalPreview || len(r.Proposals) > 0 || !slices.Contains(r.DraftChoices, "会費の次の増額はいつ？") || !strings.Contains(r.Text, "未確認・残高計算外") {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "会費の次の増額はいつ？", nil)
	if e != nil || !strings.Contains(r.Text, "通常100円 → 総額250円（+150円）") || strings.Contains(r.Text, "動画") {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, "今後の変動を調べて", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			if strings.Contains(strings.Join(turn.Previous, ""), "会費") {
				t.Fatal("端末の回答が履歴に残った")
			}
			return `{"Query":{"Kind":"recurring_increase","Start":"2032-03-15","End":"2032-08-14"}}`, nil
		}
		if len(turn.History) != 1 || strings.Contains(turn.History[0].Result, "会費") || !strings.Contains(turn.History[0].Result, `"Extra":150`) {
			t.Fatal(turn.History)
		}
		return `{"Answer":"増額があります。"}`, nil
	})
	if e != nil || len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Detail, "会費") {
		t.Fatal(r, e)
	}
}

func TestIncreaseMatched(t *testing.T) {
	s := increaseSample()
	s.linked = map[string]string{"series/b/2032-07": "actual", "bill/private-card/2032-04": "paid"}
	s.Facts = []Fact{{ID: "actual", Category: "別名", Date: "2032-08-01", Yen: yen(-250), Confidence: "confirmed"}, {ID: "paid", Category: "請求", Date: "2032-04-10", Yen: yen(-999), Confidence: "confirmed"}}
	s.Evidence = map[string]Evidence{"paid": {Included: true}}
	r, e := s.Select(Query{"recurring_increase", s.Start, s.End, ""})
	if e != nil || len(r.Increases.Items) != 3 {
		t.Fatal(e)
	}
	rows := r.Increases.Items
	if rows[0].Included != 10 || len(rows[0].Payments) != 2 || !reflect.DeepEqual(rows[2].Payments, []IncreasePayment{{"2032-08-01", 250, false, false}}) {
		t.Fatal(rows)
	}
}

func TestIncreaseFollowup(t *testing.T) {
	s := increaseSample()
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "継続支出の比較", cardSteps(t, `{"Query":{"Kind":"recurring_period","Start":"2032-03-15","End":"2032-03-15","Category":"会費"}}`, `{"Answer":"確認しました"}`))
	if e != nil || !slices.Contains(r.SpendingChoices, "次の増額はいつ？") {
		t.Fatal(e, r)
	}
	r, e = th.Discuss(t.Context(), s, 1, "次の増額はいつ？", nil)
	if e != nil || strings.Contains(r.Text, "動画") || !strings.Contains(r.Text, "2032-08-03") || len(r.Proposals) != 0 {
		t.Fatal(e, r)
	}
	q := Query{"recurring_increase", s.Start, s.End, "給与"}
	none, e := s.Select(q)
	if e != nil || len(none.Increases.Items) > 0 || !strings.Contains(none.Increases.description(), "登録済み") {
		t.Fatal(e, none)
	}
	s.Schedule.Bills = nil
	rule := s.Schedule.Rules[1]
	rule.Exceptions = nil
	rule.Every = 1
	rule.First = "2032-03-15"
	rule.ByMonth = map[time.Month]int64{3: -200, 4: -200, 5: -200, 6: -200, 7: -200}
	rule2 := rule
	rule2.ID = "second"
	s.Schedule.Rules = []Series{rule, rule2}
	q.Category = ""
	out, e := s.Select(q)
	if e != nil || out.Increases.More != 2 || len(out.Increases.Items) != 8 || !strings.Contains(out.Increases.description(), "ほか2件") {
		t.Fatal(e, out)
	}
}
