package consult

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestRecurringQuotes(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-05-14", Anchor: 15}
	line := "毎月20日に口座から教材費を2,400円支払っています。4月と8月は6,000円増額です。"
	x := recurringQuotes{Category: "教材費", Day: "20日", Normal: "2,400円", Special: "6,000円", Months: []string{"4月", "8月"}, Direction: "支払って", Increase: "増額"}
	check := func(line string, x recurringQuotes, want int64) {
		t.Helper()
		raw, _ := json.Marshal(x)
		c, e := s.quotedRecurring(recurringInput{"v", line}, string(raw))
		if e != nil || (want == 0) != (c.Question != "") || c.ByMonth[4] != want || c.ByMonth[8] != want {
			t.Fatal(line, x, c, e)
		}
	}
	check(line, x, -8400)
	check(strings.Replace(line, "4月と8月", "4月から8月", 1), x, 0)
	for _, mutate := range []func(*recurringQuotes){
		func(y *recurringQuotes) { y.Category = "交通費" },
		func(y *recurringQuotes) { y.Normal = "400円" },
		func(y *recurringQuotes) { y.Special = "6000円" },
		func(y *recurringQuotes) { y.Day = "2日" },
		func(y *recurringQuotes) { y.Special, y.Normal = y.Normal, y.Special },
		func(y *recurringQuotes) { y.Months = []string{"4月"} },
		func(y *recurringQuotes) { y.Months = []string{"4月", "9月"} },
		func(y *recurringQuotes) { y.Increase = "" },
		func(y *recurringQuotes) { y.Direction = "入金" },
	} {
		y := x
		mutate(&y)
		check(line, y, 0)
	}
	for _, tail := range []string{"ただし今月は休止", "翌月から変更", "1月は1円", "来年で終了", "本当に？", "入金もあります", "カード払い", "払っていません"} {
		check(line+tail, x, 0)
	}
	replacement := strings.ReplaceAll(line, "増額", "")
	check(replacement, x, 0)
	x.Increase = ""
	check(replacement, x, -6000)
	x.Months = nil
	x.Special = ""
	check(replacement, x, 0)
	c, e := s.quotedRecurring(recurringInput{"v", "手当として２４０円が毎月５日に入金される"}, `{"Category":"手当","Normal":"２４０円","Day":"５日","Direction":"入金"}`)
	if e != nil || c.First != "2032-01-05" || c.Yen != 240 {
		t.Fatal(c, e)
	}
}

func TestRecurringExtractionRequest(t *testing.T) {
	b, e := NewBook(fundingFixture())
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	calls := 0
	var failure error
	h := RecurringExtraction(b, func(_ context.Context, input []string) (string, error) {
		calls++
		if !reflect.DeepEqual(input, []string{"毎月の説明"}) {
			t.Fatal(input)
		}
		return `{"Execute":true}`, failure
	})
	call := func(body string, status int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/facts/recurring-extract", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || status == 200 && (!strings.Contains(w.Body.String(), `"Question":"毎月`) || strings.Contains(w.Body.String(), "Execute")) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	call(`{"Version":"old","Text":"毎月の説明"}`, 409)
	call(`{"Version":"v","Text":"a\nb"}`, 422)
	call(`{"Version":"v","Text":"a","Save":true}`, 400)
	if calls != 0 {
		t.Fatal(calls)
	}
	const body = `{"Version":"v","Text":"毎月の説明"}`
	call(body, 200)
	failure = ErrUnauthorized
	call(body, 401)
	failure = ErrQuota
	call(body, 429)
	failure = context.DeadlineExceeded
	call(body, 502)
	if calls != 4 || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal(calls)
	}
}
