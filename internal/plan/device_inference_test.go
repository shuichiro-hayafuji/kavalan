package plan

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 23Aの模擬端末。認可と推論の通信は端末ごとのTransportで完結させる。
type trialDevice struct {
	c             *Connection
	browser       string
	status, calls int
}

func (d *trialDevice) login(t *testing.T, key *rsa.PrivateKey, token string) {
	t.Helper()
	c := d.c
	target, cookie, err := c.begin()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	client := "device-" + c.Host
	id := signed(t, key, map[string]any{"aud": client, "iss": issuer, "nonce": q.Get("nonce"), "exp": time.Now().Add(time.Hour).Unix(), "sub": "fixture-owner"})
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		switch r.URL.String() {
		case auth + "/oauth/token":
			if r.FormValue("client_id") != client || digest(r.FormValue("code_verifier")) != q.Get("code_challenge") {
				t.Fatal("端末登録の不一致")
			}
			return response(200, fmt.Sprintf(`{"id_token":%q,"access_token":%q,"refresh_token":"fixture-refresh","token_type":"Bearer","expires_in":3600,"scope":%q}`, id, token, scopes))
		case issuer + "/.well-known/jwks.json":
			return response(200, fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"demo","alg":"RS256","e":"AQAB","n":%q}]}`, base64.RawURLEncoding.EncodeToString(key.N.Bytes())))
		case resource + "/models", resource + "/responses":
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Fatal("別の端末または古い認可を使用")
			}
			if r.URL.String() == resource+"/models" {
				return response(200, `{"models":[{"slug":"test","display_name":"Test","visibility":"list"}]}`)
			}
			d.calls++
			if d.status != 0 {
				return response(d.status, "")
			}
			var payload struct{ Input []struct{ Content string } }
			var turn consult.Turn
			if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Input) != 1 || json.Unmarshal([]byte(payload.Input[0].Content), &turn) != nil {
				t.Fatal("入力形式")
			}
			if turn.Question == "invalid" {
				return response(200, delta(`{"Adopt":true}`)+done)
			}
			if len(turn.History) == 0 {
				return response(200, delta(`{"Preview":{"Version":"v","Changes":[{"ID":"a","Limit":420}]}}`)+done)
			}
			if !strings.Contains(turn.History[0].Result, "Differences") {
				t.Fatal("試算結果なし")
			}
			return response(200, delta(`{"Answer":"ok"}`)+done)
		default:
			t.Fatal("契約枠以外への通信")
			return nil
		}
	})
	d.browser, err = c.finish(t.Context(), url.Values{"state": {q.Get("state")}, "code": {"fixture-code"}, "client_id": {client}}, cookie)
	if err != nil {
		t.Fatal(err)
	}
}

// 家計側とはTurnと操作のJSONだけをやり取りする。端末の認可情報は渡さない。
func (d *trialDevice) bridge(t *testing.T) consult.Next {
	return func(ctx context.Context, in consult.Turn) (string, error) {
		data, err := json.Marshal(in)
		var turn consult.Turn
		if err != nil || json.Unmarshal(data, &turn) != nil {
			t.Fatal("相談の転送")
		}
		raw, err := d.c.Next(context.WithValue(ctx, browserKey{}, d.browser), turn)
		for _, private := range []string{"fixture-", d.browser, d.c.Host} {
			if strings.Contains(string(data), private) || strings.Contains(raw, private) {
				t.Fatal("端末情報の混入")
			}
		}
		return raw, err
	}
}

func TestDeviceInference(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	phone, pc := trialDevice{c: fresh(t)}, trialDevice{c: fresh(t)}
	phone.login(t, key, "fixture-phone")
	pc.login(t, key, "fixture-pc")
	if phone.c.Host == pc.c.Host || phone.browser == pc.browser {
		t.Fatal("端末の分離")
	}
	if _, err := phone.c.authorize(t.Context(), pc.browser); !errors.Is(err, errSession) {
		t.Fatal("他端末の認可を受理")
	}
	const start, end = "2031-03-15", "2031-04-14"
	book, err := consult.NewBook(consult.Snapshot{Version: "v", Start: start, End: end, Anchor: 15, Opening: 900, Budgets: []consult.Budget{{ID: "a", Start: start, End: end, Category: "test", Mode: "daily", Limit: 123}}})
	if err != nil {
		t.Fatal(err)
	}
	var thread consult.Thread
	ask := func(d *trialDevice, revision uint64, question string, want error) consult.Reply {
		t.Helper()
		reply, e := thread.Discuss(t.Context(), book.Snapshot(), revision, question, d.bridge(t))
		if !errors.Is(e, want) {
			t.Fatalf("got %v want %v", e, want)
		}
		return reply
	}
	a := ask(&phone, 0, "試算", nil)
	ask(&pc, 0, "試算", consult.ErrStale)
	if pc.calls != 0 {
		t.Fatal("古い相談を送信")
	}
	ask(&pc, a.Revision, "invalid", consult.ErrStep)
	b := ask(&pc, a.Revision, "再試算", nil)
	if len(a.Proposals) != 1 || !reflect.DeepEqual(a.Proposals, b.Proposals) || b.PreviousCount == 0 || book.Snapshot().Budgets[0].Limit != 123 {
		t.Fatal("試算または相談の引き継ぎ")
	}
	diff := a.Proposals[0].Result.Differences
	if len(diff) != 1 || diff[0].Delta != 297 {
		t.Fatal("差額")
	}
	phone.status = 401
	before := pc.calls
	ask(&phone, b.Revision, "試算", consult.ErrUnauthorized)
	if phone.c.active != nil || pc.calls != before {
		t.Fatal("失効後に別の認可を使用")
	}
	phone.status = 0
	phone.login(t, key, "fixture-new")
	resumed := ask(&phone, b.Revision, "試算", nil)
	if resumed.Revision <= b.Revision || !reflect.DeepEqual(resumed.Proposals, b.Proposals) {
		t.Fatal("再認可後の継続")
	}
	phoneCalls := phone.calls
	pc.status = 429
	before = pc.calls
	ask(&pc, resumed.Revision, "試算", consult.ErrQuota)
	ask(&pc, resumed.Revision, "試算", consult.ErrQuota)
	if pc.calls != before+1 || phone.calls != phoneCalls {
		t.Fatal("枠切れ後に再送")
	}
}
