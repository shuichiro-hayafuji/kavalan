//go:build postgreschecks

package plan

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// OwnerTrial は隔離DB試験用。初回認可・再認可の成功を模擬し、
// 推論と失効・上限の処理は既存の契約枠クライアントを通す。
type OwnerTrial struct {
	conn          *Connection
	generation    uint64
	Status, Calls int
}

func (p *OwnerTrial) Link() {
	p.generation++
	p.conn = &Connection{simulated: true, http: &http.Client{Transport: p}, active: &session{
		browser: random(), token: "trial-access-only", model: "trial", expires: time.Now().Add(time.Hour),
	}}
}

func (p *OwnerTrial) Grant() uint64 {
	if p.conn == nil || p.conn.active == nil {
		return 0
	}
	return p.generation
}

func (p *OwnerTrial) Next(ctx context.Context, grant uint64, turn consult.Turn) (string, error) {
	if grant == 0 || grant != p.Grant() {
		return "", consult.ErrUnauthorized
	}
	return p.conn.Next(context.WithValue(ctx, browserKey{}, p.conn.active.browser), turn)
}

func (p *OwnerTrial) RoundTrip(r *http.Request) (*http.Response, error) {
	p.Calls++
	if r.Body != nil {
		defer r.Body.Close()
	}
	if r.Method != "POST" || r.URL.String() != resource+"/responses" || r.Header.Get("Authorization") != "Bearer trial-access-only" {
		return nil, errUpstream
	}
	body := "trial-error-only"
	if p.Status == 200 {
		body = `data: {"type":"response.output_text.delta","delta":"{\"Answer\":\"確認します\"}"}

data: {"type":"response.completed","response":{"status":"completed"}}

`
	}
	return &http.Response{StatusCode: p.Status, Header: http.Header{"Retry-After": {"600"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
