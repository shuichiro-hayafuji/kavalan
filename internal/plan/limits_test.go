package plan

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestPlanStopsAtProviderBoundary(t *testing.T) {
	for _, stage := range []string{"refresh", "models", "responses"} {
		for _, status := range []int{401, 403, 429} {
			t.Run(stage+http.StatusText(status), func(t *testing.T) {
				c := fresh(t)
				c.Client = "issued"
				c.active = &session{browser: "app", refresh: "fake", token: "test", expires: time.Now().Add(time.Hour)}
				endpoint := resource + "/models"
				if stage == "refresh" {
					c.active.expires = time.Now()
					endpoint = auth + "/oauth/token"
				}
				if stage == "responses" {
					c.active.model = "mock"
					endpoint = resource + "/responses"
				}
				requests := 0
				c.http.Transport = transport(func(r *http.Request) *http.Response {
					requests++
					if r.URL.String() != endpoint {
						t.Error("unexpected destination")
					}
					return response(status, "unavailable")
				})
				ctx := context.WithValue(t.Context(), browserKey{}, "app")
				raw, err := c.Next(ctx, consult.Turn{Question: "架空の相談"})
				want := consult.ErrUnauthorized
				if status == 429 {
					want = consult.ErrQuota
				}
				if raw != "" || err != want || requests != 1 || ((c.active != nil) != (status == 429)) {
					t.Fatalf("requests=%d, error=%v, retained=%t", requests, err, c.active != nil)
				}
				if raw, e := c.ExtractDay(ctx, []string{"架空の入力"}); raw != "" || e != want || requests != 1 {
					t.Fatal("領域切替後の送信", requests, e)
				}
				if status != 429 {
					if _, err := c.Next(ctx, consult.Turn{Question: "再確認"}); err != consult.ErrUnauthorized || requests != 1 {
						t.Fatal("sent after expiry")
					}
				}
			})
		}
	}
}

func TestQuotaWindow(t *testing.T) {
	now := time.Date(2032, 2, 13, 0, 0, 0, 0, time.UTC)
	for header, want := range map[string]time.Duration{"": time.Minute, "-1": time.Minute, "bad": time.Minute, "125": 125 * time.Second, now.Add(2 * time.Hour).Format(http.TimeFormat): 2 * time.Hour} {
		var s session
		s.pause(header, now)
		s.pause("1", now)
		if s.retryAt.Sub(now) != want {
			t.Fatal(header, s.retryAt)
		}
	}
}

func TestQuotaResumeAfterUserRequest(t *testing.T) {
	c := fresh(t)
	c.active = &session{browser: "app", token: "test", model: "test", expires: time.Now().Add(time.Hour)}
	ctx := context.WithValue(t.Context(), browserKey{}, "app")
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		if calls == 1 {
			res := response(429, "")
			res.Header = http.Header{"Retry-After": {"600"}}
			return res
		}
		return response(200, delta(`{"Answer":"ok"}`)+done)
	})
	if _, e := c.ExtractBalance(ctx, []string{"入力例"}); e != consult.ErrQuota || time.Until(c.active.retryAt) < 9*time.Minute {
		t.Fatal(e)
	}
	if _, e := c.Next(ctx, consult.Turn{Question: "予算"}); e != consult.ErrQuota || calls != 1 {
		t.Fatal(e, calls)
	}
	c.active.retryAt = time.Now().Add(-time.Second)
	if raw, e := c.Next(ctx, consult.Turn{Question: "予算"}); e != nil || raw != `{"Answer":"ok"}` || calls != 2 {
		t.Fatal(e, calls)
	}
}

func TestReplyAfterRelink(t *testing.T) {
	for _, status := range []int{200, 401, 403, 429} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := fresh(t)
			link := func(browser string) *session {
				return &session{browser: browser, model: "mock", token: "fixture", expires: time.Now().Add(time.Hour)}
			}
			c.active = link("before")
			next := link("after")
			ctx := context.WithValue(t.Context(), browserKey{}, "before")
			calls := 0
			c.http.Transport = transport(func(r *http.Request) *http.Response {
				if r.URL.String() == auth+"/oauth/revoke" {
					return response(200, "")
				}
				calls++
				if r.URL.String() != resource+"/responses" || calls != 1 {
					t.Fatal("unexpected request")
				}
				if err := c.signout(ctx, "before"); err != nil {
					t.Fatal(err)
				}
				c.active = next
				return response(status, delta(`{"Answer":"old"}`)+done)
			})
			got, err := c.Next(ctx, consult.Turn{Question: "架空の相談"})
			if got != "" || err != consult.ErrUnauthorized || c.active != next || !next.retryAt.IsZero() || calls != 1 {
				t.Fatal("previous authorization affected new link", err, calls)
			}
		})
	}
}

func TestSimulatorUnlinkedDuringRequest(t *testing.T) {
	for _, stage := range []string{"models", "responses"} {
		t.Run(stage, func(t *testing.T) {
			c := fresh(t)
			c.Welcomed = true
			c.active = &session{browser: "app", token: "test", expires: time.Now().Add(time.Hour),
				sim: simulator{key: digest("fixture"), scope: chatScope, until: time.Now().Add(time.Hour)}}
			if stage == "responses" {
				c.active.model = "mock"
			}
			ctx := context.WithValue(t.Context(), browserKey{}, "app")
			ctx = context.WithValue(ctx, simulatorKey{}, "fixture")
			calls := 0
			c.http.Transport = transport(func(r *http.Request) *http.Response {
				calls++
				if r.URL.String() != resource+"/"+stage || calls != 1 {
					t.Fatal("unexpected request")
				}
				if _, err := c.configureSimulator("app", ""); err != nil {
					t.Fatal(err)
				}
				if stage == "models" {
					return response(200, `{"models":[{"slug":"mock","visibility":"list","display_name":"Mock"}]}`)
				}
				return response(200, delta(`{"Answer":"old"}`)+done)
			})
			got, err := c.Next(ctx, consult.Turn{Question: "架空の相談"})
			if got != "" || err != consult.ErrUnauthorized || calls != 1 || c.active == nil {
				t.Fatal(err, calls)
			}
		})
	}
}
