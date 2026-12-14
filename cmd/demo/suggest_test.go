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
	moved := request(explanation{q, id, options.Version}, 200).Rows[0]
	if moved.Status != "updated" || moved.Before.Date != "2032-03-27" || moved.Candidate.Fact.Date != "2032-04-02" || moved.Candidate.Fact.ID != id {
		t.Fatal(moved)
	}
	request(explanation{q, id, "stale"}, 409)
	request(explanation{q, "income1", options.Version}, 422)
	for _, q := range []string{"4月31日に交通費を500円支払い", "交通費を2,00円支払い", "固定費を削除", "給与を0円入金", "3月27日の固定費を3月27日に変更"} {
		request(explanation{Text: q}, 422)
	}
}
