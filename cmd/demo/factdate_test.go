package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestFactYear(t *testing.T) {
	w := consult.ForecastWindow{Start: "2031-12-15", End: "2032-05-14"}
	for _, c := range []struct {
		raw, want string
		err       error
	}{
		{"", "", nil}, {"12月15日", "2031-12-15", nil}, {"５/１４", "2032-05-14", nil},
		{"2-29", "2032-02-29", nil}, {"2030年1月1日", "2030-01-01", nil},
		{"12月14日", "", errSpecifyYear}, {"5月15日", "", errSpecifyYear},
		{"2031-02-29", "", errInvalidDate}, {"0000-01-01", "", errInvalidDate}, {"2月30日", "", errInvalidDate},
	} {
		if got, e := factDate(c.raw, w); got != c.want || e != c.err {
			t.Errorf("%s: %s %v", c.raw, got, e)
		}
	}
	if _, e := factDate("1/1", consult.ForecastWindow{Start: "2031-01-01", End: "2032-01-01"}); e != errSpecifyYear {
		t.Fatal(e)
	}
	for _, q := range []string{"12月31日の給与を翌月2日に変更", "2031-12-31の給与を1/2に変更", "12月31日の給与は1月2日に900円入金で確定"} {
		v, e := parse(q, w)
		if e != nil || v.OriginalDate != "2031-12-31" || v.Date != "2032-01-02" || v.Confirm != strings.Contains(q, "確定") {
			t.Errorf("%s: %+v %v", q, v, e)
		}
	}
	for _, q := range []string{"1月31日の給与を翌月に変更", "去年1月2日に給与が900円入金", "12月31日の給与を6月1日に変更", "2032/1-2に給与が900円入金"} {
		if _, e := parse(q, w); e == nil {
			t.Error(q)
		}
	}
	for _, c := range [][2]string{{"1月2日", "2032年1月2日"}, {"12月2日", "2月2日"}, {"来年1月2日", "1月2日"}, {"1月2日", ""}, {"2032/1-2", "2032/1-2"}, {"32年1月2日", "32年1月2日"}} {
		if _, e := anchored(c[0]+"の給与", &fields{Action: "add", Category: "給与", Date: c[1]}, w); e == nil {
			t.Error(c)
		}
	}
}

func TestFactYearAfterBalanceUpdate(t *testing.T) {
	n := int64(900)
	b, e := consult.NewBook(consult.Snapshot{Version: "v", Start: "2031-11-15", ForecastStart: "2031-12-15", End: "2032-05-14", AsOf: "2031-12-15T08:00:00+09:00", BalanceSource: "テスト", Opening: 1100, Anchor: 15, Facts: []consult.Fact{{ID: "pay", Category: "給与", Date: "2031-12-31", Confidence: "estimated", Yen: &n}}})
	if e != nil {
		t.Fatal(e)
	}
	model := func(context.Context, []string) (string, error) {
		return `[{"Action":"add","Category":"交通費","Date":"1月3日","Amount":"900円","Direction":"out"},{"Action":"add","Category":"交通費","Date":"12月10日","Amount":"900円","Direction":"out"},null,{"Action":"add","Category":"交通費","Date":"2031年12月10日","Amount":"900円","Direction":"out"}]`, nil
	}
	for _, extract := range []extractFunc{nil, model} {
		data, _ := json.Marshal(map[string]string{"Text": "1月3日に交通費を900円支払い\n12月10日に交通費を900円支払い\n12月31日の給与は1月2日に900円入金で確定\n2031年12月10日に交通費を900円支払い"})
		r := httptest.NewRequest("POST", "/v1/facts/lines", strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		extractHandler(b, extract).ServeHTTP(w, r)
		var out groups
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Groups) != 4 {
			t.Fatal(w.Code)
		}
		g := out.Groups
		if len(g[1].Choices) != 0 || g[1].Problem != errSpecifyYear.Error() {
			t.Fatal(g[1])
		}
		for i, d := range map[int]string{0: "2032-01-03", 2: "2032-01-02", 3: "2031-12-10"} {
			if len(g[i].Choices) != 1 {
				t.Fatal(i, g[i])
			}
			c := g[i].Choices[0].Candidate
			if c.Select || c.Fact.Date != d || i == 2 && (c.Fact.ID != "pay" || c.Fact.Confidence != "confirmed") {
				t.Fatal(i, c)
			}
		}
		if b.Snapshot().Version != "v" {
			t.Fatal("preview mutated book")
		}
	}
}
