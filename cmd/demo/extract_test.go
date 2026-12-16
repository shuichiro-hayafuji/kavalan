package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestExtract(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	const lines = "4月3日に交通費を２，４００円払う\n副業の入金は2万円になる予定\n固定費を4月2日にずらしたい\nメモ"
	var called int
	invoke := func(input string, answer string, err error, want int) groups {
		t.Helper()
		h := extractHandler(b, func(ctx context.Context, x []string) (string, error) {
			called++
			if strings.Join(x, "\n") != lines {
				t.Fatal("unexpected data sent")
			}
			return answer, err
		})
		raw, _ := json.Marshal(map[string]string{"Text": input})
		r := httptest.NewRequest("POST", "/v1/facts/extract", strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out groups
		if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("got %d want %d", w.Code, want)
		}
		return out
	}
	for _, line := range []string{"", " \n　\r\n", strings.Repeat("\n", 1500) + "x", strings.Repeat("a", 301), strings.Repeat("x\n", 11)} {
		invoke(line, "", nil, 422)
	}
	if called != 0 {
		t.Fatal("invalid request sent")
	}
	spaced := "\r\n" + strings.ReplaceAll(lines, "\n", "\r\n　\r") + "\n"
	result := invoke(spaced, `[
 {"Action":"add","Category":"交通費","Date":"4月3日","Amount":"２，４００円","Direction":"out"},
 {"Action":"add","Category":"副業","Amount":"2万円","Direction":"in"},
 {"Action":"update","Category":"固定費","Date":"4月2日"},null]`, nil, 200)
	if len(result.Groups) != 4 || result.ForecastWindow != before.Window() || result.AsOf != before.AsOf {
		t.Fatal("groups")
	}
	g := result.Groups
	for i, row := range g {
		if row.Line != 2+i*2 {
			t.Fatal(row.Line)
		}
	}
	if len(g[0].Choices) != 1 || len(g[1].Choices) != 1 || len(g[2].Choices) != 6 || g[3].Problem == "" || len(g[3].Choices) != 0 {
		t.Fatal("ambiguous rows")
	}
	cost := g[0].Choices[0].Candidate
	income := g[1].Choices[0].Candidate
	if cost.Select || income.Select || *cost.Fact.Yen != -2400 || cost.Fact.Date != "2032-04-03" || *income.Fact.Yen != 20000 || income.Fact.Confidence != "unknown" || income.Fact.Date != "" {
		t.Fatal("direction or unknown")
	}
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("unexpected write")
	}
	for _, v := range []string{`[null]`, `[null,null,null,{"Select":true}]`, `[null,null,null,{"ID":"fixed"}]`, `[null,null,null,{"URL":"https://example.invalid"}]`, `[] []`} {
		invoke(lines, v, nil, 502)
	}
	invoke(lines, "", consult.ErrQuota, 429)
	invoke(lines, "", consult.ErrUnauthorized, 401)
	change := g[2].Choices[0].Candidate
	change.Select = true
	cost.Select = true
	n := int64(-2417)
	cost.Fact.Yen = &n
	r, e := b.ReviewFacts(consult.Intake{Version: result.Version, Rows: []consult.Candidate{cost, change}})
	if e != nil || r.ID == "" || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("review", e)
	}
	token := consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "confirm"}
	for range 2 {
		saved, e := b.Import(token)
		if e != nil || saved.Count != 2 {
			t.Fatal("save", e)
		}
	}
	after := b.Snapshot()
	if len(after.Facts) != len(before.Facts)+1 || after.Facts[0].Date != "2032-04-02" || *after.Facts[len(after.Facts)-1].Yen != n {
		t.Fatal("unexpected change")
	}
}
func TestSourceQuotes(t *testing.T) {
	for _, test := range []struct {
		line string
		f    fields
	}{
		{"交通費を2400円支払い", fields{Action: "add", Category: "交通費", Direction: "in", Amount: "2400円"}},
		{"交通費を12400円支払い", fields{Action: "add", Category: "交通費", Direction: "out", Amount: "2400円"}},
		{"交通費を2400円支払い", fields{Action: "add", Category: "交通費", Direction: "out", Amount: "2400円", Date: "4月3日"}},
		{"3月31日に交通費", fields{Action: "add", Category: "家賃", Date: "3月31日"}},
		{"交通費を4月31日に変更", fields{Action: "update", Category: "交通費", Date: "4月31日"}},
		{"交通費を2,00円支払い", fields{Action: "add", Category: "交通費", Direction: "out", Amount: "2,00円"}},
		{"交通費を3月1日から4月2日に変更", fields{Action: "update", Category: "交通費", OriginalDate: "4月2日", Date: "3月1日"}},
		{"交通費を500円と200円", fields{Action: "add", Category: "交通費", Amount: "500円", Direction: "out"}},
	} {
		if _, e := anchored(test.line, &test.f, sample().Window()); e == nil {
			t.Errorf("accepted %s", test.line)
		}
	}
	v, e := anchored("固定費を2032-03-27から4/2に変更", &fields{Action: "update", Category: "固定費", OriginalDate: "2032-03-27", Date: "4/2"}, sample().Window())
	if e != nil || v.Date != "2032-04-02" || v.OriginalDate != "2032-03-27" || !v.Update {
		t.Fatal(v, e)
	}
}

func TestExplicitConfirmationOverridesModelAdd(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	h := extractHandler(b, func(context.Context, []string) (string, error) {
		return `[{"Action":"add","Category":"給与","Date":"4月15日","Direction":"in","Amount":"82000円"},{"Action":"add","Category":"給与","Date":"4月15日","Direction":"in","Amount":"80000円"}]`, nil
	})
	req := httptest.NewRequest("POST", "/v1/facts/extract", strings.NewReader(`{"Text":"4月15日の給与は82000円入金で確定\n4月15日の給与は80000円入金で確定？"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var result groups
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Groups) != 2 || len(result.Groups[0].Choices) != 1 || len(result.Groups[1].Choices) != 0 {
		t.Fatal(w.Code, result)
	}
	r := result.Groups[0].Choices[0]
	if r.Before == nil || r.Candidate.Fact.ID != "income1" || r.Candidate.Select || r.Candidate.Fact.Confidence != "confirmed" {
		t.Fatal(r)
	}
}

func TestPendingChoicesLocalAndModel(t *testing.T) {
	const text = "4月5日に追加収入で7000円入金"
	for _, model := range []bool{false, true} {
		for index, want := range []struct{ income, missing, added int }{
			{1, 1, 1}, // 別の予定
			{0, 1, 0}, // 日付を補う
			{1, 0, 0}, // 金額を補う
		} {
			s := sample()
			s.Facts = append(s.Facts, consult.Fact{ID: "missing", Category: "追加収入", Date: "2032-04-05", Confidence: "unknown"})
			b, err := consult.NewBook(s)
			if err != nil {
				t.Fatal(err)
			}
			before := b.Snapshot()
			var extract extractFunc
			called := false
			if model {
				extract = func(_ context.Context, lines []string) (string, error) {
					called = true
					if !reflect.DeepEqual(lines, []string{text}) {
						t.Fatal("入力行以外のデータ")
					}
					return `[{"Action":"add","Category":"追加収入","Date":"4月5日","Amount":"7000円","Direction":"in"}]`, nil
				}
			}
			w := httptest.NewRecorder()
			raw, _ := json.Marshal(map[string]string{"Text": text})
			req := httptest.NewRequest("POST", "/v1/facts/lines", strings.NewReader(string(raw)))
			req.Header.Set("Content-Type", "application/json")
			extractHandler(b, extract)(w, req)
			var response groups
			if called != model || w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || len(response.Groups) != 1 || len(response.Groups[0].Choices) != 3 {
				t.Fatal(model, w.Code, w.Body.String())
			}
			rows := response.Groups[0].Choices
			if rows[0].Before != nil || rows[1].Before == nil || rows[1].Before.ID != "pending" || rows[1].AmountDelta == nil || *rows[1].AmountDelta != 1000 {
				t.Fatal(rows)
			}
			for _, r := range rows {
				if r.Candidate.Select || r.Candidate.Fact.Confidence != "estimated" || r.Candidate.Fact.Date != "2032-04-05" {
					t.Fatal(r)
				}
			}
			if rows[2].Before == nil || rows[2].Before.ID != "missing" || rows[2].Before.Yen != nil || rows[2].AmountDelta != nil {
				t.Fatal(rows[2])
			}
			chosen := rows[index].Candidate
			chosen.Select = true
			in := consult.Intake{Version: response.Version, Rows: []consult.Candidate{chosen}}
			rev, e := b.ReviewFacts(in)
			if e != nil || rev.ID == "" || rev.After.Unknown.Income != want.income || rev.After.Unknown.MissingAmount != want.missing || rev.After.Funding.Total != 0 || !reflect.DeepEqual(b.Snapshot(), before) {
				t.Fatal(index, e)
			}
			key := consult.ConfirmImport{ID: rev.ID, Version: rev.Version, OperationID: "choice"}
			saved, e := b.Import(key)
			if e != nil || saved.Count != 1 {
				t.Fatal(e)
			}
			again, e := b.Import(key)
			if e != nil || !reflect.DeepEqual(saved, again) || len(b.Snapshot().Facts) != len(before.Facts)+want.added {
				t.Fatal("再送", e)
			}
			if _, e = b.ReviewFacts(in); e != consult.ErrStale {
				t.Fatal(e)
			}
		}
	}
}

func TestFactSourceLines(t *testing.T) {
	b, err := consult.NewBook(sample())
	if err != nil {
		t.Fatal(err)
	}
	h := extractHandler(b, nil)
	for _, n := range []int{1, 10, 11} {
		raw, _ := json.Marshal(map[string]string{"Text": strings.Repeat("\n\t\n4月3日に交通費を2400円支払い\n", n)})
		r := httptest.NewRequest("POST", "/v1/facts/lines", strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if n > 10 {
			if w.Code != 422 {
				t.Fatal(w.Code)
			}
			continue
		}
		var out groups
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Groups) != n {
			t.Fatal(w.Code)
		}
		for i, g := range out.Groups {
			if g.Line != 3*i+3 || len(g.Choices) != 1 || g.Choices[0].Candidate.Select {
				t.Fatal(i, g.Line)
			}
		}
	}
}
