package main

import (
	"encoding/json"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExplanation(t *testing.T) {
	h := server()
	request := func(v explanation, code int) consult.Suggested {
		t.Helper()
		data, _ := json.Marshal(v)
		req := httptest.NewRequest("POST", "http://"+addr+"/v1/facts/suggest", strings.NewReader(string(data)))
		req.Header.Set("Origin", "http://"+addr)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var out consult.Suggested
		if w.Code != code || code == 200 && json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%+v %v", v, w)
		}
		return out
	}
	add := request(explanation{Text: "4月3日に交通費を2,400円支払い"}, 200)
	c := add.Rows[0].Candidate
	if c.Select || c.Fact.Category != "交通費" || *c.Fact.Yen != -2400 || c.Fact.Date != "2032-04-03" {
		t.Fatal(c)
	}
	income := request(explanation{Text: "副業で8000円入金"}, 200).Rows[0].Candidate.Fact
	if income.Confidence != "unknown" || *income.Yen != 8000 || income.Category != "副業" {
		t.Fatal(income)
	}
	const q = "固定費を4月2日に変更"
	options := request(explanation{Text: q}, 200)
	if len(options.Options) != 6 || len(options.Rows) != 0 {
		t.Fatal(options)
	}
	id := options.Options[0].ID
	moved := request(explanation{Text: q, Target: id, Version: options.Version}, 200).Rows[0]
	if moved.Status != "updated" || moved.Before.Date != "2032-03-27" || moved.Candidate.Fact.Date != "2032-04-02" || moved.Candidate.Fact.ID != id {
		t.Fatal(moved)
	}
	request(explanation{Text: q, Target: id, Version: "stale"}, 409)
	request(explanation{Text: q, Target: "income1", Version: options.Version}, 422)
	for _, q := range []string{"4月31日に交通費を500円支払い", "交通費を2,00円支払い", "固定費を削除", "給与を0円入金", "3月27日の固定費を3月27日に変更"} {
		request(explanation{Text: q}, 422)
	}
}

func TestNextMonth(t *testing.T) {
	window := consult.ForecastWindow{Start: "2032-01-01", End: "2032-12-31"}
	for _, tc := range []struct{ q, from, to string }{
		{"３月２７日の固定費の引き落としを翌月に変更", "2032-03-27", "2032-04-27"},
		{"3月27日の固定費を翌月10日に延期", "2032-03-27", "2032-04-10"},
		{"12月31日の固定費を翌月にずらす", "2032-12-31", "2033-01-31"},
		{"1月29日の固定費を翌月に変更", "2032-01-29", "2032-02-29"},
	} {
		v, e := parse(tc.q, window)
		if e != nil || !v.Update || v.OriginalDate != tc.from || v.Date != tc.to || v.Category != "固定費" || v.Yen != nil {
			t.Fatal(tc, v, e)
		}
	}
	for _, q := range []string{"固定費を翌月0日に変更", "1月31日の固定費を翌月に変更", "1月3日の固定費を翌月30日に変更", "2月31日の固定費を翌月に変更"} {
		if _, e := parse(q, window); e == nil {
			t.Fatal(q)
		}
	}
}

func TestConfirmExistingEstimate(t *testing.T) {
	for _, tc := range []struct {
		line, date    string
		amount, delta int64
	}{
		{"4月15日の給与を確定", "2032-04-15", 81000, 0},
		{"４月１５日の給与は４月１６日に８２，０００円入金で確定", "2032-04-16", 82000, 1000},
		{"4月15日の給与は80000円入金で確定", "2032-04-15", 80000, -1000},
	} {
		b, err := consult.NewBook(sample())
		if err != nil {
			t.Fatal(err)
		}
		before := b.Snapshot()
		intent, err := parse(tc.line, before.Window())
		if err != nil {
			t.Fatal(tc, err)
		}
		rows := suggestions(before, intent).Rows
		if len(rows) != 1 || rows[0].Status != "updated" || rows[0].Candidate.Select || rows[0].AmountDelta == nil || *rows[0].AmountDelta != tc.delta {
			t.Fatal(tc, rows)
		}
		row := rows[0].Candidate
		if row.Fact.ID != "income1" || row.Fact.Confidence != "confirmed" || row.Fact.Date != tc.date || *row.Fact.Yen != tc.amount {
			t.Fatal(row)
		}
		row.Select = true
		input := consult.Intake{Version: before.Version, Rows: []consult.Candidate{row}}
		review, e := b.ReviewFacts(input)
		if e != nil || review.ID == "" {
			t.Fatal(e, review.ID)
		}
		for i, d := range review.Before.Forecast.Days {
			want := int64(0)
			if d.Date >= "2032-04-15" {
				want -= 81000
			}
			if d.Date >= tc.date {
				want += tc.amount
			}
			if review.After.Forecast.Days[i].Closing-d.Closing != want {
				t.Fatal(tc, d.Date)
			}
		}
		b.Discard(review.ID)
		if b.Snapshot().Version != before.Version {
			t.Fatal("discard changed snapshot")
		}
		review, e = b.ReviewFacts(input)
		if e != nil {
			t.Fatal(e)
		}
		confirm := consult.ConfirmImport{ID: review.ID, Version: before.Version, OperationID: "confirm"}
		for range 2 {
			result, e := b.Import(confirm)
			if e != nil || result.Count != 1 {
				t.Fatal(e)
			}
		}
		after := b.Snapshot()
		if len(after.Facts) != len(before.Facts) || len(suggestions(after, intent).Rows) != 0 {
			t.Fatal("duplicate")
		}
		overview, e := after.Cashflow()
		if e != nil || len(overview.EstimatedIncome) != 4 || overview.BeforePaydays[0].Payday != tc.date || overview.BeforePaydays[0].Confidence != "confirmed" {
			t.Fatal(e, overview.BeforePaydays)
		}
	}
}
func TestRejectUnclearConfirmation(t *testing.T) {
	for _, line := range []string{"4月15日の給与は未確定", "4月15日の給与は確定？", "4月15日の給与は80000円出金で確定", "3月27日の固定費を確定", "給与を確定", "4月15日の給与は4月31日に確定", "4月15日の給与は0円入金で確定"} {
		if v, e := parse(line, sample().Window()); e == nil && len(suggestions(sample(), v).Rows) > 0 {
			t.Fatal(line)
		}
	}
}

func suggestions(s consult.Snapshot, v consult.FactIntent) consult.Suggested {
	out, _ := checkedSuggestions(s, v)
	return out
}
