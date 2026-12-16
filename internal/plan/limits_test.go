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
				if status != 429 {
					if _, err := c.Next(ctx, consult.Turn{Question: "再確認"}); err != consult.ErrUnauthorized || requests != 1 {
						t.Fatal("sent after expiry")
					}
				}
			})
		}
	}
}
