package plan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
)

// 3ab2bfb で取得した8種類の架空リクエストの本文を順に照合する。
func TestSkillRequestParity(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock-secret", model: "test", expires: time.Now().Add(time.Hour)}
	ctx := context.WithValue(t.Context(), browserKey{}, "local")
	h := sha256.New()
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		if r.URL.String() != resource+"/responses" {
			t.Fatal("unexpected endpoint")
		}
		body, e := io.ReadAll(r.Body)
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Contains(body, []byte("mock-secret")) || bytes.Contains(body, []byte("fixture")) != (calls == 0) ||
			bytes.Contains(body, []byte("2032-02-13")) != (calls == 1 || calls == 2) ||
			bytes.Contains(body, []byte("入力例")) != (calls >= 3) {
			t.Fatal("領域外の送信", calls)
		}
		h.Write(body)
		calls++
		return response(200, delta(`{"Answer":"ok"}`)+done)
	})
	const day = "2032-02-13の予定"
	const week = "2032-02-13の週の振り返り"
	w, _, _ := application.WeekSkill(week)
	for _, turn := range []consult.Turn{
		{Question: "支出を確認", Previous: []string{"fixture"}},
		{Question: day, DaySkills: application.DaySkills(day)},
		{Question: week, DaySkills: []application.Skill{w}},
	} {
		if _, err := c.Next(ctx, turn); err != nil {
			t.Fatal(err)
		}
	}
	for _, extract := range []func(context.Context, []string) (string, error){c.Extract, c.ExtractBalance, c.ExtractRecurring, c.ExtractDay, c.ExtractTask} {
		if _, err := extract(ctx, []string{"入力例"}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 8 {
		t.Fatal(calls)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "51f970c496a379ea7439d632f105d33934a23c477ae125bcdc555a6c6e4836e9" {
		t.Fatal(got)
	}
}

func TestLargeInputBeforeAuthentication(t *testing.T) {
	c := fresh(t)
	c.http.Transport = transport(func(*http.Request) *http.Response { t.Fatal("unexpected request"); return nil })
	large := strings.Repeat("a", 512<<10)
	if _, e := c.Extract(t.Context(), []string{large}); e != errUpstream {
		t.Fatal(e)
	}
	if _, e := c.Next(t.Context(), consult.Turn{Question: large}); e != errUpstream {
		t.Fatal(e)
	}
}
