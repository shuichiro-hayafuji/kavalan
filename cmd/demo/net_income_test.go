package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestGrossAmountNotAvailable(t *testing.T) {
	window := sample().Window()
	line := "4月20日の賞与は額面18万円入金"
	if v, e := anchored(line, &fields{Action: "add", Category: "賞与", Date: "4月20日", Amount: "18万円", Direction: "in"}, window); e == nil && v.Yen != nil {
		t.Errorf("model included gross %d", *v.Yen)
	}
	if v, e := parse("4月20日の賞与は額面180000円入金", window); e == nil && v.Yen != nil {
		t.Errorf("local included gross %d as %s", *v.Yen, v.Category)
	}
}

func TestNetIncomeInputs(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		line, category, date string
		want                 int64
	}{
		{"4月15日の給与は額面10万円、手取り82000円", "給与", "2032-04-15", 82000},
		{"４月２０日の賞与は総支給額１８０，０００円、差引支給額１４０，０００円", "賞与", "2032-04-20", 140000},
		{"2032年5月1日にサインオンボーナスの手取り12万円入金予定", "サインオンボーナス", "2032-05-01", 120000},
		{"業務委託報酬は振込額14500円", "業務委託報酬", "", 14500},
	} {
		v, e := parse(tc.line, s.Window())
		if e != nil || !v.NetIncome || v.Category != tc.category || v.Date != tc.date || v.Yen == nil || *v.Yen != tc.want {
			t.Fatal(tc, v, e)
		}
		rows := suggestions(s, v).Rows
		if len(rows) == 0 || rows[0].Candidate.Select || rows[0].Candidate.Evidence.Source != "本人の説明（手取り額）" || (rows[0].Candidate.Fact.Confidence == "unknown") != (tc.date == "") {
			t.Fatal(rows)
		}
	}
	for _, line := range []string{"4月15日の給与は額面100000円", "賞与は総支給額50000円入金", "報酬は税引前8万円", "給与は控除額8500円", "給料は額面1万円、手取り2万円", "賞与は手取り1 2万円", "賞与は手取り8万円か9万円", "賞与は手取り8万円入金しない", "賞与は手取り0円", "賞与は手取り100000万円", "賞与は手取り900円、手取り100円", "4月15日の給与は額面100000円入金で確定"} {
		if _, e := parse(line, s.Window()); e == nil {
			t.Fatal(line)
		}
	}
}

func TestNetIncomeBatch(t *testing.T) {
	for _, ai := range []bool{false, true} {
		b, e := consult.NewBook(sample())
		if e != nil {
			t.Fatal(e)
		}
		before := b.Snapshot()
		var model extractFunc
		if ai {
			model = func(context.Context, []string) (string, error) {
				return `[{"Action":"add","Category":"賞与","Amount":"18万円","Date":"4月20日","Direction":"in"},{"Action":"add","Category":"給与","Date":"4月15日","Amount":"10万円","Direction":"in"},null]`, nil
			}
		}
		data, _ := json.Marshal(map[string]string{"Text": "4月20日の賞与は額面18万円入金\n4月15日の給与は額面10万円、手取り82000円\n副業は手取り7000円"})
		request := httptest.NewRequest("POST", "/v1/facts/lines", bytes.NewReader(data))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		extractHandler(b, model)(w, request)
		var out groups
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Groups) != 3 {
			t.Fatal(w.Code, w.Body.String())
		}
		g := out.Groups
		if g[0].Problem != consult.PayQuestion || len(g[0].Choices) != 0 || len(g[1].Choices) != 2 || len(g[2].Choices) != 1 || g[2].Choices[0].Candidate.Fact.Confidence != "unknown" {
			t.Fatal(g)
		}
		update := g[1].Choices[1]
		if update.Before == nil || update.Before.ID != "income1" || update.AmountDelta == nil || *update.AmountDelta != 1000 || update.Candidate.Select || update.Candidate.Fact.Confidence != "estimated" || !reflect.DeepEqual(before, b.Snapshot()) {
			t.Fatal(update)
		}
		c := update.Candidate
		c.Select = true
		r, e := b.ReviewFacts(consult.Intake{Version: out.Version, Rows: []consult.Candidate{c}})
		if e != nil || r.ID == "" {
			t.Fatal(e)
		}
		for range 2 {
			if _, e = b.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "net"}); e != nil {
				t.Fatal(e)
			}
		}
		after := b.Snapshot()
		if len(after.Facts) != len(before.Facts) || *after.Facts[1].Yen != 82000 {
			t.Fatal(after.Facts)
		}
	}
}

func TestConfirmNetPay(t *testing.T) {
	s := sample()
	for _, tc := range []struct{ line, want string }{
		{"4月15日の給与は手取り82000円で確定", "2032-04-15"},
		{"4月15日の給与は4月16日に額面10万円、手取り82000円入金で確定", "2032-04-16"},
	} {
		v, e := parse(tc.line, s.Window())
		if e != nil {
			t.Fatal(e)
		}
		rows := suggestions(s, v).Rows
		if len(rows) != 1 || rows[0].Candidate.Fact.ID != "income1" || rows[0].Candidate.Fact.Date != tc.want || rows[0].Candidate.Fact.Confidence != "confirmed" || *rows[0].AmountDelta != 1000 {
			t.Fatal(v, rows)
		}
	}
	for _, q := range []string{"給与は手取り82000円で確定", "4月15日の給与は手取り82000円見込みで確定", "4月15日の給与は額面10万円で確定"} {
		if _, e := parse(q, s.Window()); e == nil {
			t.Fatal(q)
		}
	}
}
