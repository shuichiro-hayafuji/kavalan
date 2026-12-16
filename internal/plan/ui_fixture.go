//go:build uichecks

package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"
)

type uiTransport func(*http.Request) (*http.Response, error)

func (f uiTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// UIConnection は画面テスト専用。外部通信と実アカウントの設定を使わない。
func UIConnection(t *testing.T, facts bool, answer func(string) string) *Connection {
	t.Helper()
	scope := chatScope
	if facts {
		scope = factsScope
	}
	client := &http.Client{Transport: uiTransport(func(r *http.Request) (*http.Response, error) {
		var payload struct{ Input []struct{ Content string } }
		if r.Method != "POST" || r.URL.String() != resource+"/responses" || json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Input) != 1 {
			t.Error("想定外のモデル呼び出し")
			return nil, errUpstream
		}
		data, _ := json.Marshal(answer(payload.Input[0].Content))
		stream := fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":%s}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n", data)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(stream)), Header: http.Header{}}, nil
	})}
	return &Connection{simulated: true, registration: registration{Welcomed: true}, http: client, active: &session{
		browser: random(), token: "test", model: "test", expires: time.Now().Add(time.Hour),
		sim: simulator{code: digest("01234567"), scope: scope, attempts: 5, until: time.Now().Add(10 * time.Minute)},
	}}
}
