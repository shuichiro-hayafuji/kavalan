package plan

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan/skills"
)

type transport func(*http.Request) *http.Response

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func response(code int, s string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(s))}
}
func fresh(t *testing.T) *Connection {
	t.Helper()
	c, e := Open(filepath.Join(t.TempDir(), "plan"))
	if e != nil {
		t.Fatal(e)
	}
	c.http.Transport = transport(func(*http.Request) *http.Response { t.Error("unexpected request"); return response(500, "") })
	return c
}
func visit(h http.Handler, path, browser, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Kavalan-Plan", "chatgpt")
	if browser != "" {
		r.AddCookie(&http.Cookie{Name: cookie, Value: browser})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func signed(t *testing.T, k *rsa.PrivateKey, claims map[string]any) string {
	enc := base64.RawURLEncoding.EncodeToString
	b, _ := json.Marshal(claims)
	data := enc([]byte(`{"alg":"RS256","kid":"demo"}`)) + "." + enc(b)
	hash := sha256.Sum256([]byte(data))
	sig, e := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, hash[:])
	if e != nil {
		t.Fatal(e)
	}
	return data + "." + enc(sig)
}

const scopes = "resource.invoke chatgpt.tokens.use.direct"

func TestSignIn(t *testing.T) {
	k, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"ok", "nonce", "aud", "iss", "exp", "scope", "account", "signature"} {
		t.Run(mode, func(t *testing.T) {
			c := fresh(t)
			if mode == "account" {
				c.Client = "issued"
				c.SubjectHash = digest("original")
			}
			h := c.Wrap(http.NotFoundHandler())
			start := visit(h, "/v1/plan/start", "", "{}")
			var a struct{ URL string }
			if json.Unmarshal(start.Body.Bytes(), &a) != nil {
				t.Fatal("start")
			}
			u, _ := url.Parse(a.URL)
			q := u.Query()
			b := start.Result().Cookies()[0]
			if !b.HttpOnly || b.SameSite != http.SameSiteLaxMode || u.Host != "auth.openai.com" || q.Get("nonce") == "" || q.Get("state") == "" || q.Get("redirect_uri") != callback || q.Get("code_challenge_method") != "S256" {
				t.Fatal("start parameters")
			}
			if mode == "ok" && (q.Get("client_id") != agent || q.Get("agent_name_hint") != "KAVALAN" || q.Get("ext_agent_host_id") != c.Host) {
				t.Fatal("initial registration")
			}
			claims := map[string]any{"aud": "issued", "iss": issuer, "nonce": q.Get("nonce"), "exp": time.Now().Add(time.Hour).Unix(), "sub": "fictional-user"}
			scope := scopes
			switch mode {
			case "nonce", "aud", "iss":
				claims[mode] = "invalid"
			case "exp":
				claims["exp"] = 1
			case "scope":
				scope = "openid"
			}
			id := signed(t, k, claims)
			if mode == "signature" {
				id += "bad"
			}
			access := "test-access"
			completed := 0
			c.http.Transport = transport(func(r *http.Request) *http.Response {
				switch r.URL.String() {
				case auth + "/oauth/token":
					if r.FormValue("redirect_uri") != callback || r.FormValue("client_id") != "issued" || digest(r.FormValue("code_verifier")) != q.Get("code_challenge") || r.FormValue("resource") != resource {
						t.Error("grant")
					}
					return response(200, fmt.Sprintf(`{"id_token":%q,"access_token":%q,"refresh_token":"test-refresh","token_type":"Bearer","expires_in":3600,"scope":%q}`, id, access, scope))
				case issuer + "/.well-known/jwks.json":
					return response(200, fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"demo","alg":"RS256","e":"AQAB","n":%q}]}`, base64.RawURLEncoding.EncodeToString(k.N.Bytes())))
				case resource + "/responses":
					if r.Header.Get("Authorization") != "Bearer "+access {
						t.Error("wrong session")
					}
					completed++
					return response(200, delta(`{"Answer":"ok"}`)+done)
				case resource + "/models":
					return response(200, `{"models":[{"slug":"hidden","visibility":"hide","display_name":"Hide"},{"slug":"test","visibility":"list","display_name":"Demo"}]}`)
				case auth + "/oauth/revoke":
					if r.FormValue("token") != "test-refresh" {
						t.Error("revoke")
					}
					return response(200, "")
				default:
					t.Error("unexpected destination")
					return response(500, "")
				}
			})
			path := "/auth/callback?client_id=issued&code=fake&state=" + q.Get("state")
			for _, attempt := range [][2]string{{path, "bad"}, {path + "bad", b.Value}, {path + "&state=second", b.Value}} {
				if visit(h, attempt[0], attempt[1], "").Header().Get("Location") != "/?plan=failed" {
					t.Fatal("state or browser")
				}
			}
			w := visit(h, path, b.Value, "")
			if mode != "ok" {
				if c.active != nil || w.Header().Get("Location") != "/?plan=failed" {
					t.Fatal("invalid credential accepted")
				}
				return
			}
			if w.Header().Get("Location") != "/" || c.active == nil {
				t.Fatal("callback")
			}
			sessionID := w.Result().Cookies()[0].Value
			if sessionID == b.Value || visit(h, path, b.Value, "").Header().Get("Location") == "/" {
				t.Fatal("replay")
			}
			status := visit(h, "/v1/plan", sessionID, "").Body.String()
			if !strings.Contains(status, `"Welcome":true`) || !strings.Contains(status, `"Model":"Demo"`) {
				t.Fatal("welcome")
			}
			if visit(h, "/v1/consult/chat", sessionID, "{}").Code != 401 || visit(h, "/v1/plan/ack", "bad", "{}").Code != 401 || visit(h, "/v1/plan/ack", sessionID, "{}").Code != 200 {
				t.Fatal("welcome gate")
			}
			ask := func(conn *Connection, browser string) {
				t.Helper()
				before := completed
				book, err := consult.NewBook(consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-04-14", Anchor: 15})
				if err != nil {
					t.Fatal(err)
				}
				handler := conn.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, conn.Next))
				reply := visit(handler, "/v1/consult/chat", browser, `{"Question":"test"}`)
				if reply.Code != 200 || !strings.Contains(reply.Body.String(), `"Text":"ok"`) || completed != before+1 {
					t.Fatal("inference did not complete", reply.Code, completed)
				}
			}
			ask(c, sessionID)
			file, _ := os.ReadFile(c.path)
			for _, s := range []string{sessionID, "fictional-user", "test-access", "test-refresh", id} {
				if strings.Contains(string(file), s) {
					t.Fatal("secret on disk")
				}
			}
			if visit(h, "/v1/plan/stop", sessionID, "{}").Code != 200 || c.active != nil {
				t.Fatal("logout")
			}
			reopened, e := Open(filepath.Dir(c.path))
			if e != nil || reopened.active != nil || !reopened.Welcomed || reopened.Host != c.Host || reopened.Client != "issued" {
				t.Fatal("registration")
			}
			// Macの試作で再起動を挟み、発行済みの登録と新しい認可を組み合わせる。
			reopened.http.Transport = c.http.Transport
			next := reopened.Wrap(http.NotFoundHandler())
			restart := visit(next, "/v1/plan/start", "", "{}")
			if json.Unmarshal(restart.Body.Bytes(), &a) != nil {
				t.Fatal("restart")
			}
			again, err := url.Parse(a.URL)
			if err != nil {
				t.Fatal("restart URL")
			}
			first := q
			q = again.Query()
			if q.Get("client_id") != "issued" || q.Has("agent_name_hint") || q.Get("ext_agent_host_id") != c.Host || q.Get("redirect_uri") != callback {
				t.Fatal("registration changed")
			}
			for _, field := range []string{"state", "nonce", "code_challenge"} {
				if q.Get(field) == "" || q.Get(field) == first.Get(field) {
					t.Fatal(field)
				}
			}
			claims["nonce"] = q.Get("nonce")
			id = signed(t, k, claims)
			access = "new-access"
			// 再認可のコールバックでは client_id が省略される場合がある。
			returned := visit(next, "/auth/callback?code=second&state="+q.Get("state"), restart.Result().Cookies()[0].Value, "")
			if returned.Header().Get("Location") != "/" || reopened.active == nil {
				t.Fatal("returning callback")
			}
			current := returned.Result().Cookies()[0].Value
			if current == sessionID || visit(next, "/v1/consult/chat", sessionID, "{}").Code != 401 {
				t.Fatal("old session accepted")
			}
			ask(reopened, current)
			if completed != 2 {
				t.Fatal(completed)
			}
		})
	}
}
func TestConcurrentRefresh(t *testing.T) {
	c := fresh(t)
	c.active = &session{browser: "one", refresh: "old"}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		if r.FormValue("refresh_token") != "old" {
			t.Error("wrong refresh token")
		}
		return response(200, `{"access_token":"new","refresh_token":"rotated","token_type":"Bearer","expires_in":3600}`)
	})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, e := c.authorize(context.Background(), "one")
			if e != nil || s.refresh != "rotated" {
				t.Error("refresh")
			}
		})
	}
	wg.Wait()
	if calls != 1 {
		t.Fatal(calls)
	}
}
func delta(s string) string {
	b, _ := json.Marshal(s)
	return "data: {\"type\":\"response.output_text.delta\",\"delta\":" + string(b) + "}\n\n"
}

const done = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"

func TestPartial(t *testing.T) {
	d := delta(`{"Answer":"test"}`)
	for _, body := range []string{d, delta("{") + done, d + "data: {\"type\":\"response.failed\"}\n\n" + done, delta(strings.Repeat("a", 33000)) + done, d + strings.Replace(done, `"completed"`, `"incomplete"`, 1)} {
		if s, e := consume(strings.NewReader(body)); e == nil || s != "" {
			t.Fatal("partial output")
		}
	}
}
func TestConsult(t *testing.T) {
	const day = "2031-03-15"
	b, e := consult.NewBook(consult.Snapshot{Version: "v", Start: day, End: "2031-04-14", Anchor: 15, Opening: 900, Budgets: []consult.Budget{{ID: "a", Start: day, End: "2031-04-14", Category: "test", Mode: "daily", Limit: 123}}})
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	const path = "/v1/consult/chat"
	const question = `{"Question":"test"}`
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(question)))
	if w.Code != 409 {
		t.Fatal("stale demo")
	}
	for _, code := range []int{200, 401, 429, 502, 403, 400} {
		c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
		calls := 0
		c.http.Transport = transport(func(r *http.Request) *http.Response {
			calls++
			if r.URL.String() != resource+"/responses" || r.Header.Get("Authorization") != "Bearer mock-access" {
				t.Error("destination")
			}
			buf, _ := io.ReadAll(r.Body)
			s := string(buf)
			if strings.Contains(s, "mock-access") || !strings.Contains(s, `"store":false`) || !strings.Contains(s, `"stream":true`) || !strings.Contains(s, `"model":"test"`) {
				t.Error("payload")
			}
			if code == 400 {
				return response(200, delta(`{"URL":"https://invalid.example"}`)+done)
			}
			if code != 200 {
				return response(code, "provider-private-detail")
			}
			switch calls {
			case 1:
				return response(200, delta(`{"Query":{"Kind":"budgets","Start":"2031-03-15","End":"2031-03-15"}}`)+done)
			case 2:
				return response(200, delta(`{"Preview":{"Version":"v","Changes":[{"ID":"a","Limit":420}]}}`)+done)
			default:
				if strings.Contains(s, "2031-03-22") || !strings.Contains(s, "Differences") {
					t.Error("summary")
				}
				return response(200, delta(`{"Answer":"ok"}`)+done)
			}
		})
		if visit(h, path, "wrong", question).Code != 401 || visit(h, path, "local", "{").Code != 400 || calls != 0 {
			t.Fatal("unvalidated data")
		}
		w := visit(h, path, "local", question)
		want := code
		if code == 403 {
			want = 401
		}
		if code == 400 {
			want = 502
		}
		if w.Code != want || strings.Contains(w.Body.String(), "provider-private-detail") {
			t.Fatalf("code %d got %d", code, w.Code)
		}
		if code == 200 && (calls != 3 || !strings.Contains(w.Body.String(), "2031-03-22") || b.Snapshot().Budgets[0].Limit != 123) {
			t.Fatal("preview")
		}
	}
}

func TestExtractScope(t *testing.T) {
	c := fresh(t)
	c.active = &session{browser: "current", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var request struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Instructions != skills.Facts || len(request.Input) != 1 || request.Input[0].Content != `["test"]` {
			t.Error("unexpected model context")
		}
		return response(200, delta("[null]")+done)
	})
	h := c.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, e := c.Extract(r.Context(), []string{"test"})
		if e != nil || s != "[null]" {
			t.Fatal("extract", e)
		}
	}))
	const path = "/v1/facts/extract"
	if visit(h, path, "current", "{}").Code != 401 {
		t.Fatal("welcome gate")
	}
	c.Welcomed = true
	if visit(h, path, "other", "{}").Code != 401 {
		t.Fatal("browser gate")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader("{}")))
	if w.Code != 409 || calls != 0 {
		t.Fatal("stale mode")
	}
	if visit(h, path, "current", "{}").Code != 200 || calls != 1 {
		t.Fatal("single request")
	}
}

func TestPlanningExtractScope(t *testing.T) {
	for _, tc := range []struct {
		path, prompt string
		extract      func(*Connection, context.Context, []string) (string, error)
	}{
		{"/v1/day/extract", skills.Schedule, (*Connection).ExtractDay},
		{"/v1/facts/recurring-extract", skills.Recurring, (*Connection).ExtractRecurring},
		{"/v1/day/task-extract", skills.Task, (*Connection).ExtractTask},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := fresh(t)
			c.active = &session{browser: "current", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
			calls := 0
			c.http.Transport = transport(func(r *http.Request) *http.Response {
				calls++
				var request struct {
					Instructions string
					Input        []struct{ Content string }
				}
				if json.NewDecoder(r.Body).Decode(&request) != nil || request.Instructions != tc.prompt || len(request.Input) != 1 || request.Input[0].Content != `["test"]` {
					t.Error("unexpected model context")
				}
				return response(200, delta("[null]")+done)
			})
			h := c.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				s, e := tc.extract(c, r.Context(), []string{"test"})
				if e != nil || s != "[null]" {
					t.Fatal("extract", e)
				}
			}))
			path := tc.path
			if visit(h, path, "current", "{}").Code != 401 {
				t.Fatal("welcome gate")
			}
			c.Welcomed = true
			if visit(h, path, "other", "{}").Code != 401 {
				t.Fatal("browser gate")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader("{}")))
			if w.Code != 409 || calls != 0 {
				t.Fatal("stale mode")
			}
			if visit(h, path, "current", "{}").Code != 200 || calls != 1 {
				t.Fatal("single request")
			}
		})
	}
}

func TestScopedCardPurchase(t *testing.T) {
	const day = "2031-03-15"
	s := consult.Snapshot{Version: "v", Start: day, End: "2031-05-14", Anchor: 15, Opening: 10000,
		Budgets: []consult.Budget{
			{ID: "chosen", Category: "food", Start: day, End: "2031-04-14", Mode: "daily", Limit: 900},
			{ID: "unrelated", Category: "hobby", Start: day, End: "2031-04-14", Mode: "daily", Limit: 200},
			{ID: "later", Category: "food", Start: "2031-04-15", End: "2031-05-14", Mode: "daily", Limit: 700}},
		Policies: map[string]string{"chosen": "policy-for-use", "later": "later-note", "unrelated": "other-note"}}
	b, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var body struct{ Input []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 {
			t.Fatal(err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 {
			t.Fatal(err)
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"budget_refs","Start":"2031-04-14","End":"2031-04-14","Category":"food"}}`)+done)
		case 2:
			var result consult.Selection
			raw := turn.History[0].Result
			if json.Unmarshal([]byte(raw), &result) != nil || len(result.Refs) != 1 || result.Refs[0].ID != "chosen" || strings.Contains(raw, "Limit") || strings.Contains(raw, "Spent") || strings.Contains(raw, "Policies") || strings.Contains(raw, "Payment") {
				t.Fatal(raw)
			}
			return response(200, delta(`{"Shopping":{"Version":"v","BudgetID":"chosen","Use":"2031-04-14","Payment":"2031-05-10","Amount":30}}`)+done)
		case 3:
			raw := turn.History[1].Result
			if !strings.Contains(raw, "policy-for-use") || strings.Contains(raw, "later-note") || strings.Contains(raw, "other-note") {
				t.Fatal(raw)
			}
			return response(200, delta(`{"Answer":"ok"}`)+done)
		default:
			t.Fatal("unexpected request")
			return nil
		}
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"food"}`)
	if w.Code != 200 || calls != 3 || b.Snapshot().Budgets[0].Spent != 0 {
		t.Fatal(w.Code, calls)
	}
}

func TestYearEndDelay(t *testing.T) {
	salary, bill := int64(400), int64(-500)
	s := consult.Snapshot{Version: "v", Start: "2034-11-15", ForecastStart: "2034-12-15", AsOf: "2034-12-15T00:00:00+09:00", BalanceSource: "test", End: "2035-01-14", Anchor: 15, Opening: 200,
		Facts: []consult.Fact{
			{ID: "pay", Category: "給与", Date: "2034-12-30", Confidence: "estimated", Yen: &salary},
			{ID: "other", Category: "固定費", Date: "2034-12-31", Confidence: "confirmed", Yen: &bill},
		}}
	b, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, "年を省略") {
			t.Fatal("missing calendar context")
		}
		var turn consult.Turn
		if json.Unmarshal([]byte(body.Input[0].Content), &turn) != nil || turn.Start != s.ForecastStart || turn.End != s.End || len(turn.History) != calls-1 {
			t.Fatal("wrong forecast window")
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"estimated_income","Category":"給与","Start":"2034-12-30","End":"2034-12-30"}}`)+done)
		case 2:
			var selection consult.Selection
			if json.Unmarshal([]byte(turn.History[0].Result), &selection) != nil || len(selection.Facts) != 1 || selection.Facts[0].ID != "pay" {
				t.Fatal("wrong selection")
			}
			return response(200, delta(`{"Funding":{"Version":"v","Delays":[{"FactID":"pay","Date":"2035-01-03"}]}}`)+done)
		case 3:
			var f consult.FundingResult
			if json.Unmarshal([]byte(turn.History[1].Result), &f) != nil || f.Current.Total != 0 || f.Proposed.Total != 300 || len(f.Proposed.Deadlines) != 1 || f.Proposed.Deadlines[0].Date != "2034-12-31" {
				t.Fatal("wrong deadline")
			}
			return response(200, delta(`{"Answer":"ok"}`)+done)
		default:
			t.Fatal("unexpected request")
			return nil
		}
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"12月30日の給与が1月3日に遅れたら副業はいくら必要？"}`)
	if w.Code != 200 || calls != 3 || b.Snapshot().Facts[0].Date != "2034-12-30" {
		t.Fatal(w.Code, calls)
	}
}

func TestDailyPreviewSummary(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	s := consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-04-14", Anchor: 15, Opening: 400, Budgets: []consult.Budget{{ID: "a", Start: "2031-03-15", End: "2031-04-14", Category: "demo", Mode: "daily", Limit: 123, Spent: 12}}}
	salary := int64(300)
	s.Opening = 100
	s.Facts = []consult.Fact{{ID: "pay", Category: "income", Date: s.Start, Yen: &salary, Confidence: "estimated"}}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		if calls == 1 {
			return response(200, delta(`{"DailyPreview":{"Version":"v","BudgetID":"a","Yen":9}}`)+done)
		}
		buf, _ := io.ReadAll(r.Body)
		raw := string(buf)
		if strings.Contains(raw, "2031-03-22") || !strings.Contains(raw, "2031-04-14") || !strings.Contains(raw, "179") || !strings.Contains(raw, "291") || !strings.Contains(raw, "Differences") {
			t.Error("missing conversion or unexpected daily rows")
		}
		return response(200, delta(`{"Answer":"ok"}`)+done)
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return consult.NewBook(s) }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"demo"}`)
	if w.Code != 200 || calls != 2 || !strings.Contains(w.Body.String(), "2031-03-22") {
		t.Fatal(w.Code, calls)
	}
}

func TestRecurringExtractionEndToEnd(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "current", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	b, e := consult.NewBook(consult.Snapshot{Version: "local", Start: "2031-12-15", End: "2032-05-14", Anchor: 15, Opening: 765432})
	if e != nil {
		t.Fatal(e)
	}
	const text = "毎月20日に教材費を2400円払っていて、4月と8月は6000円です"
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		var request struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Instructions != skills.Recurring || len(request.Input) != 1 || request.Input[0].Content != `["`+text+`"]` {
			t.Error("unexpected input")
		}
		return response(200, delta(`{"Category":"教材費","Day":"20日","Normal":"2400円","Special":"6000円","Months":["4月","8月"],"Direction":"払って","Increase":""}`)+done)
	})
	h := c.Wrap(consult.RecurringExtraction(b, c.ExtractRecurring))
	w := visit(h, "/v1/facts/recurring-extract", "current", `{"Version":"local","Text":"`+text+`"}`)
	var result struct {
		First   string
		Yen     int
		ByMonth map[string]int
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.First != "2031-12-20" || result.Yen != -2400 || result.ByMonth["4"] != -6000 || result.ByMonth["8"] != -6000 || len(b.Snapshot().Facts) != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestInvoiceLookupByModel(t *testing.T) {
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-06-14", Anchor: 15, Opening: 9999}
	b, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	rev, err := b.ReviewSchedule(consult.ScheduleInput{Version: s.Version,
		Rules: []consult.Series{{ID: "ticket", Card: "A", Category: "定期券", First: "2032-03-16", Last: "2032-03-16", Every: 1, MonthsLater: 1, PaymentDay: 10, Yen: -71}},
		Bills: []consult.Bill{{Card: "A", Payment: "2032-04-10", Amount: 83, Confirmed: true}, {Card: "A", Payment: "2032-05-10", Amount: 95}, {Card: "private-card", Payment: "2032-04-10", Amount: 1234}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(consult.ConfirmImport{ID: rev.ID, Version: rev.Version, OperationID: "seed"}); err != nil {
		t.Fatal(err)
	}
	version := b.Snapshot().Version
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, `"Kind":"invoices"`) {
			t.Fatal("invoice instruction missing", err)
		}
		var turn consult.Turn
		if json.Unmarshal([]byte(body.Input[0].Content), &turn) != nil || len(turn.History) != calls-1 || strings.Contains(body.Input[0].Content, "private-card") {
			t.Fatal("unexpected model context")
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"invoices","Category":"A","Start":"2032-04-10","End":"2032-04-10"}}`)+done)
		case 2:
			raw := turn.History[0].Result
			if !strings.Contains(raw, `"Pending":71`) || !strings.Contains(raw, `"Unassigned":83`) || strings.Contains(raw, "2032-05-10") || strings.Contains(raw, "ticket") {
				t.Fatal(raw)
			}
			return response(200, delta(`{"Query":{"Kind":"invoices","Category":"A","Start":"2032-05-10","End":"2032-05-10"}}`)+done)
		case 3:
			raw := turn.History[1].Result
			if !strings.Contains(raw, `"Total":95`) || !strings.Contains(raw, `"Confidence":"estimated"`) || strings.Contains(raw, "定期券") {
				t.Fatal(raw)
			}
			return response(200, delta(`{"Answer":"4月の定期券は未確認、5月分の請求は見込みです。"}`)+done)
		default:
			t.Fatal("unexpected request")
			return nil
		}
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"Aの4月10日と5月10日の請求の内訳は？"}`)
	var reply consult.Reply
	if w.Code != 200 || calls != 3 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.Sources) != 2 || len(reply.Proposals) != 0 || b.Snapshot().Version != version {
		t.Fatal(w.Code, calls, w.Body.String())
	}
}

func TestPolicyProviderScope(t *testing.T) {
	const day = "2031-03-20"
	s := consult.Snapshot{Version: "one", Start: "2031-03-15", End: "2031-05-14", Anchor: 15,
		Budgets: []consult.Budget{
			{ID: "a", Category: "food", Start: "2031-03-15", End: "2031-04-14", Mode: "daily", Limit: 10},
			{ID: "b", Category: "food", Start: "2031-04-15", End: "2031-05-14", Mode: "daily", Limit: 20},
			{ID: "c", Category: "social", Start: "2031-03-15", End: "2031-04-14", Mode: "daily", Limit: 30}},
		Policies:      map[string]string{"a": "normal-note", "b": "next-note", "c": "other-note"},
		PolicyWindows: []consult.PolicyWindow{{Category: "food", Start: day, End: day, Pause: true}}}
	for _, kind := range []string{"policies", "policy_period"} {
		t.Run(kind, func(t *testing.T) {
			c := fresh(t)
			c.Welcomed = true
			c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
			calls := 0
			c.http.Transport = transport(func(r *http.Request) *http.Response {
				calls++
				var body struct{ Input []struct{ Content string } }
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 {
					t.Fatal(err)
				}
				var turn consult.Turn
				raw := body.Input[0].Content
				if err := json.Unmarshal([]byte(raw), &turn); err != nil || len(turn.History) != calls-1 {
					t.Fatal(err)
				}
				if strings.Contains(raw, "other-note") || strings.Contains(raw, "next-note") || strings.Contains(raw, "normal-note") != (calls == 2 && kind == "policy_period") {
					t.Fatal("policy scope")
				}
				if calls == 1 {
					return response(200, delta(fmt.Sprintf(`{"Query":{"Kind":"%s","Category":"food","Start":"%s","End":"%s"}}`, kind, day, day))+done)
				}
				var data consult.Selection
				if err := json.Unmarshal([]byte(turn.History[0].Result), &data); err != nil {
					t.Fatal(err)
				}
				if kind == "policies" {
					if len(data.PolicySpans) != 0 || len(data.Policies) != 0 || !strings.Contains(data.PolicyScopes["a"], "休止") {
						t.Fatal("pause")
					}
				} else if len(data.PolicySpans) != 3 || !data.PolicySpans[1].Pause || data.PolicySpans[1].Text != "" {
					t.Fatal("period")
				}
				return response(200, delta(`{"Answer":"ok"}`)+done)
			})
			b, err := consult.NewBook(s)
			if err != nil {
				t.Fatal(err)
			}
			h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
			w := visit(h, "/v1/consult/chat", "local", `{"Question":"food"}`)
			if w.Code != 200 {
				t.Fatal(w.Code, calls)
			}
			var reply consult.Reply
			e := json.Unmarshal(w.Body.Bytes(), &reply)
			if e != nil || calls != 2 || len(reply.Sources) != 1 || len(reply.Proposals) != 0 {
				t.Fatal(calls, e)
			}
		})
	}
}

func TestModelCardPreview(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	s := consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-05-14", Anchor: 15, Opening: 100, Budgets: []consult.Budget{{ID: "a", Category: "demo", Start: "2031-03-15", End: "2031-04-14", Mode: "daily", Limit: 300}}}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		buf, _ := io.ReadAll(req.Body)
		var request struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if json.Unmarshal(buf, &request) != nil || len(request.Input) == 0 || !strings.Contains(request.Instructions, "CardPreview") {
			t.Fatal("missing instructions")
		}
		var turn consult.Turn
		if json.Unmarshal([]byte(request.Input[0].Content), &turn) != nil || len(turn.History) != (calls-1)%4 {
			t.Fatal("history", calls)
		}
		switch calls {
		case 5:
			var last struct {
				Card  *consult.CardPreview
				Daily *consult.DailyConversion
			}
			if !strings.Contains(request.Instructions, "ReviseCard") || len(turn.Previous) != 1 || json.Unmarshal([]byte(turn.Previous[0]), &last) != nil || last.Card == nil || last.Card.Fee != 2 || last.Card.Amount != 80 || last.Daily == nil || last.Daily.Yen != 10 {
				t.Fatal("missing prior card or daily input")
			}
			return response(200, delta(`{"ReviseCard":{"Version":"v","Fee":0}}`)+done)
		case 6:
			var revised consult.FundingResult
			if json.Unmarshal([]byte(turn.History[0].Result), &revised) != nil || revised.Proposed.Total != 210 || revised.Proposed.BeforeAvailable != 130 {
				t.Fatal("incorrect revised summary")
			}
			return response(200, delta(`{"Answer":"再計算しました"}`)+done)
		case 1:
			return response(200, delta(`{"Query":{"Kind":"budget_refs","Category":"demo","Start":"2031-03-15","End":"2031-03-15"}}`)+done)
		case 2:
			return response(200, delta(`{"DailyPreview":{"Version":"v","BudgetID":"a","Yen":10}}`)+done)
		case 3:
			return response(200, delta(`{"CardPreview":{"Version":"v","BudgetID":"a","Amount":80,"Payment":"2031-04-20","Fee":2,"AvailableFrom":"2031-04-17"}}`)+done)
		}
		var plan consult.FundingResult
		if json.Unmarshal([]byte(turn.History[2].Result), &plan) != nil || plan.Current.Total != 210 || plan.Proposed.Total != 212 || plan.Proposed.BeforeAvailable != 130 || strings.Contains(turn.History[1].Result, "2031-03-22") {
			t.Fatal("incorrect summary")
		}
		return response(200, delta(`{"Answer":"比較しました"}`)+done)
	})
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", fmt.Sprintf(`{"ThreadID":"%s","Question":"日額を変更して一部をカードで払うと？"}`, id))
	var r consult.Reply
	if w.Code != 200 || calls != 4 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Funding) != 1 || len(r.Proposals) != 1 || r.Proposals[0].Result.Daily == nil || !strings.Contains(r.Text, "比較しました") {
		t.Fatal(w.Code, calls, r.Text)
	}
	w = visit(h, "/v1/consult/chat", "local", fmt.Sprintf(`{"ThreadID":"%s","Revision":1,"Question":"さっきの条件で手数料をなくしたケースも見たい"}`, id))
	var next consult.Reply
	if w.Code != 200 || calls != 6 || json.Unmarshal(w.Body.Bytes(), &next) != nil || len(next.Proposals) != 1 || next.Proposals[0].Result.Daily == nil || next.Proposals[0].Result.Daily.Yen != 10 || len(next.Funding) != 1 || next.Funding[0].Moves[0].Fee != 0 || book.Snapshot().Budgets[0].Limit != 300 {
		t.Fatal(w.Code, calls, next.Text)
	}
}

func TestBudgetSlotAndNewPreview(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	s := consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-04-14", Anchor: 15, Opening: 100, Budgets: []consult.Budget{{ID: "other", Category: "unrelated", Mode: "daily", Start: "2031-03-15", End: "2031-03-21", Limit: 50}}}
	book, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		buf, _ := io.ReadAll(r.Body)
		raw := string(buf)
		if strings.Contains(raw, "unrelated") || strings.Contains(raw, "2031-03-22") {
			t.Error("照会対象外の費目または日別残高")
		}
		if calls == 3 || calls == 5 {
			var body struct{ Input []struct{ Content string } }
			var turn consult.Turn
			if json.Unmarshal(buf, &body) != nil || len(body.Input) != 1 || json.Unmarshal([]byte(body.Input[0].Content), &turn) != nil || len(turn.History) == 0 {
				t.Fatal("送信内容を確認できません")
			}
			counts := turn.History[len(turn.History)-1].BudgetGapCounts
			if counts == nil || counts.Current != 1 || counts.Proposed == nil || *counts.Proposed != 1 {
				t.Error("未設定区間数が一致しません", counts)
			}
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"budget_slots","Start":"2031-03-15","End":"2031-04-14","Category":"food"}}`)+done)
		case 2:
			if !strings.Contains(raw, "Slots") {
				t.Error("未設定期間なし")
			}
			return response(200, delta(`{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"food","Start":"2031-03-15","Mode":"rate","Yen":91}]}}`)+done)
		case 4:
			return response(200, delta(`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"food","Yen":85}]}}`)+done)
		case 5:
			if !strings.Contains(raw, "2635") {
				t.Error("修正後の期間総額がありません")
			}
			return response(200, delta(`{"Answer":"ok"}`)+done)
		default:
			if !strings.Contains(raw, "2821") || !strings.Contains(raw, "Differences") {
				t.Error("変換結果なし")
			}
			return response(200, delta(`{"Answer":"ok"}`)+done)
		}
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, c.Next))
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	w := visit(h, "/v1/consult/chat", "local", fmt.Sprintf(`{"ThreadID":"%s","Question":"food"}`, id))
	if w.Code != 200 || calls != 3 || !strings.Contains(w.Body.String(), "2031-03-22") || len(book.Snapshot().Budgets) != 1 {
		t.Fatal(w.Code, calls)
	}
	w = visit(h, "/v1/consult/chat", "local", fmt.Sprintf(`{"ThreadID":"%s","Revision":1,"Question":"もう少し下げると？"}`, id))
	var reply consult.Reply
	if w.Code != 200 || calls != 5 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.BudgetChecks) != 2 || len(reply.BudgetChecks[1].Gaps) != 1 || reply.BudgetChecks[1].Gaps[0].Category != "unrelated" || len(reply.Proposals) != 1 || len(reply.Funding) != 1 || !strings.Contains(reply.Text, "91円から85円") || len(book.Snapshot().Budgets) != 1 {
		t.Fatal(w.Code, calls, reply.Text)
	}
}

func TestRecurringComparisonByModel(t *testing.T) {
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-06-14", Anchor: 15, Opening: 1000}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := book.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Rules: []consult.Series{
		{ID: "private-id", Category: "動画", First: "2032-03-20", Every: 1, Card: "private-card", PaymentDay: 25, Yen: -20, Last: "2032-04-14"},
		{ID: "unrelated", Category: "private-name", First: "2032-04-15", Every: 1, Yen: -41},
	}})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := book.Import(consult.ConfirmImport{ID: draft.ID, Version: draft.Version, OperationID: "seed"})
	if err != nil {
		t.Fatal(err)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, `"Kind":"recurring_change"`) {
			t.Fatal("instructions", err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 || strings.Contains(body.Input[0].Content, "private-") {
			t.Fatal("context", err)
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"recurring_period","Start":"2032-03-15","End":"2032-03-15","Category":""}}`)+done)
		case 2:
			if !strings.Contains(turn.History[0].Result, `"End":"2032-04-14"`) {
				t.Fatal("end")
			}
			return response(200, delta(`{"Query":{"Kind":"recurring_change","Start":"2032-04-15","End":"2032-04-15","Category":"動画"}}`)+done)
		case 3:
			raw := turn.History[1].Result
			if !strings.Contains(raw, `"DueDelta":-20`) || strings.Contains(strings.ReplaceAll(raw, saved.Version, ""), "41") || !strings.Contains(raw, "利用終了") {
				t.Fatal(raw)
			}
			return response(200, delta(`{"Answer":"動画の予定が終了し、決済見込みが20円減ります。"}`)+done)
		default:
			t.Fatal("unexpected provider call")
			return nil
		}
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"今期の継続支出と、動画の次期の増減は？"}`)
	var reply consult.Reply
	if w.Code != 200 || calls != 3 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.Sources) != 2 || !strings.Contains(reply.Sources[1].Detail, "動画") || len(reply.Proposals) != 0 || book.Snapshot().Version != saved.Version {
		t.Fatal(w.Code, calls, w.Body.String())
	}
}

func TestStopDatesByModel(t *testing.T) {
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-06-14", Anchor: 15, Opening: 35}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := book.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Rules: []consult.Series{
		{ID: "private-id", Category: "動画", First: "2032-03-20", Every: 1, Card: "private-card", PaymentDay: 25, Yen: -20},
		{ID: "private-other", Category: "private-name", First: "2032-04-15", Every: 1, Yen: -2},
	}})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := book.Import(consult.ConfirmImport{ID: draft.ID, Version: draft.Version, OperationID: "seed"})
	if err != nil {
		t.Fatal(err)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock-access", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, `"Kind":"recurring_stop"`) {
			t.Fatal("instructions", err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 || strings.Contains(body.Input[0].Content, "private-") {
			t.Fatal("context", err)
		}
		if calls > 1 {
			x := turn.History[calls-2]
			var selection consult.Selection
			if err := json.Unmarshal([]byte(x.Result), &selection); err != nil || selection.Stop == nil || len(selection.Facts)+len(selection.Budgets) > 0 || strings.Contains(x.Result, "動画") || x.BudgetGapCounts == nil || x.BudgetGapCounts.Current != 1 {
				t.Fatal(err, x)
			}
			o := selection.Stop
			if o.Before.Funding != 29 || o.Before.FirstGap.Date != "2032-04-25" || o.After.Closing != int64(11-20*(calls-2)) || o.After.Funding != int64(9*(calls-2)) {
				t.Fatal(x)
			}
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"recurring_stop","Start":"2032-03-31","End":"2032-06-14","Category":"動画"}}`)+done)
		case 2:
			return response(200, delta(`{"Query":{"Kind":"recurring_stop","Start":"2032-04-30","End":"2032-06-14","Category":"動画"}}`)+done)
		case 3:
			return response(200, delta(`{"Answer":"今月末なら補填不要、来月末なら9円必要です。予算未設定のため暫定です。"}`)+done)
		default:
			t.Fatal("calls")
			return nil
		}
	})
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"動画を今月末でやめたら？来月末とも比較して"}`)
	var reply consult.Reply
	if w.Code != 200 || calls != 3 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.Sources) != 2 || !strings.Contains(reply.Sources[1].Detail, "2032-05-25") || len(reply.BudgetChecks) != 1 || len(reply.Proposals) > 0 || book.Snapshot().Version != saved.Version {
		t.Fatal(w.Code, calls, w.Body.String())
	}
}

func TestCardCycleExtractionEndToEnd(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "current", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	b, e := consult.NewBook(consult.Snapshot{Version: "local", Start: "2032-03-15", End: "2032-09-14", Anchor: 15})
	if e != nil {
		t.Fatal(e)
	}
	const text = "2032年3月31日から3ヶ月ごとに見本定期券を見本カードで900円で購入。引落日は翌月10日です。"
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		var request struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || !strings.Contains(request.Instructions, "翌月引落") || len(request.Input) != 1 || request.Input[0].Content != `["`+text+`"]` {
			t.Error("unexpected input")
		}
		return response(200, delta(`{"Category":"見本定期券","First":"2032年3月31日","Every":"3ヶ月ごと","Normal":"900円","Card":"見本カード","Payment":"翌月10日"}`)+done)
	})
	h := c.Wrap(consult.RecurringExtraction(b, c.ExtractRecurring))
	w := visit(h, "/v1/facts/recurring-extract", "current", `{"Version":"local","Text":"`+text+`"}`)
	var rule consult.Series
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rule) != nil || rule.Every != 3 || rule.First != "2032-03-31" || rule.Card != "見本カード" || rule.Yen != -900 || rule.PaymentDay != 10 || rule.MonthsLater != 1 || len(b.Snapshot().Facts) != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestModelIncreaseFunding(t *testing.T) {
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15, Opening: 40}
	book, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	rev, e := book.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Rules: []consult.Series{
		{ID: "private-id", Category: "private-name", First: "2032-03-20", Every: 1, Card: "private-card", PaymentDay: 12, MonthsLater: 1, Yen: -20, ByMonth: map[time.Month]int64{3: -100}},
	}})
	if e != nil {
		t.Fatal(e)
	}
	saved, e := book.Import(consult.ConfirmImport{ID: rev.ID, Version: rev.Version, OperationID: "seed"})
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, `"IncreaseFunding"`) {
			t.Fatal("instructions", err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 || strings.Contains(body.Input[0].Content, "private-") {
			t.Fatal("context", err)
		}
		if calls == 1 {
			return response(200, delta(`{"Query":{"Kind":"recurring_increase","Start":"2032-03-15","End":"2032-05-14","Category":""}}`)+done)
		}
		if calls == 2 {
			if !strings.Contains(turn.History[0].Result, `"Date":"2032-04-12"`) {
				t.Fatal(turn.History)
			}
			return response(200, delta(fmt.Sprintf(`{"IncreaseFunding":{"Version":%q,"Through":"2032-04-12"}}`, turn.Version))+done)
		}
		x := turn.History[calls-2]
		var totals struct {
			Current struct {
				Total int64
				First *consult.Deadline
			}
		}
		if json.Unmarshal([]byte(x.Result), &totals) != nil || totals.Current.First == nil || totals.Current.First.Date != "2032-04-12" || strings.Contains(x.Result, "Closing") || strings.Contains(x.Result, "Periods") || x.BudgetGapCounts == nil || x.BudgetGapCounts.Current != 1 {
			t.Fatal(x)
		}
		if calls == 3 && totals.Current.Total == 60 {
			return response(200, delta(fmt.Sprintf(`{"IncreaseFunding":{"Version":%q,"Through":"2032-04-12","AvailableFrom":"2032-04-11","TrialNet":35}}`, turn.Version))+done)
		}
		if calls != 4 || totals.Current.Total != 25 {
			t.Fatal(calls, x)
		}
		return response(200, delta(`{"Answer":"予算未設定のため暫定です。"}`)+done)
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return book, nil
	}, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"次の増額の引落までに必要な手取りと4月11日に副業で35円入る場合の残りは？"}`)
	var r consult.Reply
	if w.Code != 200 || calls != 4 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Disclosure == nil || r.Disclosure.Route != "chatgpt" || r.Disclosure.Calls != 4 || r.Disclosure.Results != 3 || len(r.Sources) != 3 || !strings.Contains(r.Sources[1].Detail, "60円") || !strings.Contains(r.Sources[2].Detail, "35円") || !strings.Contains(r.Sources[2].Detail, "25円") || len(r.Funding) != 1 || r.Funding[0].Current.Total != 25 || r.TrialIncome == nil || len(r.Proposals) > 0 || book.Snapshot().Version != saved.Version || !strings.Contains(r.Text, "暫定") {
		t.Fatal(w.Code, calls, w.Body.String())
	}
}

func TestModelPeriodPreview(t *testing.T) {
	spent := int64(6)
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 40, Budgets: []consult.Budget{
		{ID: "f", Category: "食費", Start: "2032-03-15", End: "2032-04-14", Limit: 36, Spent: spent, Mode: "daily"},
		{ID: "s", Category: "交際費", Start: "2032-03-15", End: "2032-04-14", Limit: 20, Mode: "dated", Payment: "2032-03-15"},
	}}
	book, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, `"PeriodPreview"`) {
			t.Fatal("instructions", err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 {
			t.Fatal(err)
		}
		if calls == 1 {
			return response(200, delta(`{"Query":{"Kind":"policies","Category":"食費","Start":"2032-03-15","End":"2032-03-15"}}`)+done)
		}
		if !strings.Contains(turn.History[0].Result, `"Spent":6`) {
			t.Fatal("missing spent")
		}
		if calls == 2 {
			return response(200, delta(`{"Query":{"Kind":"policies","Category":"交際費","Start":"2032-03-15","End":"2032-03-15"}}`)+done)
		}
		if calls != 3 || !strings.Contains(turn.History[1].Result, `"ID":"s"`) {
			t.Fatal(calls)
		}
		return response(200, delta(`{"PeriodPreview":{"Version":"v","BudgetID":"f","Unit":"remaining","Yen":32,"OffsetBudgetID":"s"}}`)+done)
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return book, nil
	}, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"食費の残り32円を守って交際費で調整して"}`)
	var r consult.Reply
	if w.Code != 200 || calls != 3 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Disclosure == nil || r.Disclosure.Route != "chatgpt" || r.Disclosure.Results != 2 || len(r.Sources) != 3 || len(r.Proposals) != 1 || !strings.Contains(r.Text, "期間総額は38円") || book.Snapshot().Version != "v" {
		t.Fatal(w.Code, calls, r.Text, r.Disclosure)
	}
	d := r.Proposals[0].Result.Differences
	if len(d) != 2 || d[0].After != 38 || d[1].After != 8 {
		t.Fatal(d)
	}
}

func TestModelAwaitingExpenses(t *testing.T) {
	debit, income := int64(-70), int64(20)
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 40, Facts: []consult.Fact{
		{ID: "private-debit", Category: "private-label", Date: "2032-03-16", Yen: &debit, Confidence: "unknown"},
		{ID: "private-income", Category: "private-credit", Date: "2032-03-15", Yen: &income, Confidence: "estimated"},
	}}
	book, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, `"IncludeAwaitingExpenses"`) {
			t.Fatal("instructions", err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 {
			t.Fatal(err)
		}

		if strings.Contains(body.Input[0].Content, "private-") {
			t.Fatal("unexpected detail")
		}
		if calls == 1 {
			return response(200, delta(`{"Funding":{"Version":"v","IncludeAwaitingExpenses":true}}`)+done)
		}
		var f consult.FundingResult
		if err := json.Unmarshal([]byte(turn.History[calls-2].Result), &f); err != nil || !f.IncludeAwaitingExpenses || f.PendingCount != 1 || f.PendingAmount != 70 || f.FirstIncrease == nil || f.FirstIncrease.Date != "2032-03-16" {
			t.Fatal(err, f.PendingCount)
		}
		if calls == 2 && f.Proposed.Total == 10 {
			return response(200, delta(`{"Funding":{"Version":"v","IncludeAwaitingExpenses":true,"ExcludeEstimatedIncome":true}}`)+done)
		}
		if calls != 3 || f.Proposed.Total != 30 || f.ExcludedCount != 1 {
			t.Fatal(calls, f.Proposed.Total)
		}
		return response(200, delta(`{"Answer":"確認待ちの支出を含めると10円、見込み入金も除くと30円必要です。"}`)+done)
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return book, nil
	}, c.Next))

	w := visit(h, "/v1/consult/chat", "local", `{"Question":"確認待ちの支出を含めた場合と、さらに見込み入金を除いた場合を比較して"}`)
	var r consult.Reply
	if w.Code != 200 || calls != 3 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Disclosure == nil || r.Disclosure.Results != 2 || len(r.Funding) != 2 || len(r.Proposals) != 0 || book.Snapshot().Version != "v" {
		t.Fatal(w.Code, calls, r.Disclosure, len(r.Funding))
	}
}

func TestModelInvoiceComparison(t *testing.T) {
	book, e := consult.NewBook(consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15, Opening: 200})
	if e != nil {
		t.Fatal(e)
	}
	a := consult.Bill{Card: "A", Payment: "2032-04-11", Amount: 50}
	for i, bills := range [][]consult.Bill{
		{a, {Card: "A", Payment: "2032-03-23", Amount: 30}, {Card: "private-card", Payment: a.Payment, Amount: 9999}},
		{{Card: "A", Payment: a.Payment, Amount: 40, Confirmed: true}},
	} {
		r, err := book.ReviewSchedule(consult.ScheduleInput{Version: book.Snapshot().Version, Bills: bills})
		if err != nil {
			t.Fatal(err)
		}
		_, err = book.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: []string{"first", "second"}[i]})
		if err != nil {
			t.Fatal(err)
		}
	}
	version := book.Snapshot().Version
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, "invoice_month_change") {
			t.Fatal(err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 || strings.Contains(body.Input[0].Content, "private-card") || strings.Contains(body.Input[0].Content, "9999") {
			t.Fatal("scope", calls, err)
		}
		if calls == 1 {
			return response(200, delta(`{"Query":{"Kind":"invoice_revision","Category":"A","Start":"2032-04-01","End":"2032-04-30"}}`)+done)
		}
		var result consult.Selection
		if err := json.Unmarshal([]byte(turn.History[calls-2].Result), &result); err != nil || len(result.InvoiceComparisons) != 1 {
			t.Fatal(err)
		}
		row := result.InvoiceComparisons[0]
		wantDelta, wantReference := int64(-10), int64(50)
		if calls == 3 {
			wantDelta, wantReference = 10, 30
		}
		if row.Delta == nil || row.Reference == nil || *row.Delta != wantDelta || row.Reference.Amount != wantReference {
			t.Fatal(calls, row)
		}
		if calls == 2 {
			return response(200, delta(`{"Query":{"Kind":"invoice_month_change","Category":"A","Start":"2032-03-15","End":"2032-04-30"}}`)+done)
		}
		return response(200, delta(`{"Answer":"前回比 -10円、前月比 +10円です。"}`)+done)
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return book, nil
	}, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"4月のAの請求の前回比と前月比は？"}`)
	var r consult.Reply
	if w.Code != 200 || calls != 3 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Sources) != 2 || !strings.Contains(r.Sources[0].Detail, "前回比 -10円") || !strings.Contains(r.Sources[1].Detail, "前月比 +10円") || book.Snapshot().Version != version {
		t.Fatal(w.Code, calls, r.Sources)
	}
}

func TestModelBalanceDates(t *testing.T) {
	pay, pending := int64(12345), int64(-45678)
	debit, fee, refund := int64(-40), int64(-5), int64(45)
	book, e := consult.NewBook(consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-30", Anchor: 15, Opening: 30, Facts: []consult.Fact{
		{ID: "private-pending", Category: "非公開", Date: "2032-04-15", Yen: &pending, Confidence: "unknown"},
		{ID: "private-missing", Category: "非公開", Confidence: "unknown"},
		{ID: "private-debit", Category: "非公開", Date: "2032-03-16", Yen: &debit, Confidence: "confirmed"},
		{ID: "private-fee", Category: "非公開", Date: "2032-03-17", Yen: &fee, Confidence: "confirmed"},
		{ID: "private-refund", Category: "非公開", Date: "2032-03-17", Yen: &refund, Confidence: "confirmed"},
		{ID: "private-income", Category: "給与", Date: "2032-04-15", Yen: &pay, Confidence: "estimated"}}})
	if e != nil {
		t.Fatal(e)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, "UnknownBreakdown") || !strings.Contains(body.Instructions, "before_paydays") || !strings.Contains(body.Instructions, "period_cash") {
			t.Fatal(err)
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(body.Input[0].Content), &turn); err != nil || len(turn.History) != calls-1 || strings.Contains(body.Input[0].Content, "private-") || strings.Contains(body.Input[0].Content, "非公開") || strings.Contains(body.Input[0].Content, "12345") || strings.Contains(body.Input[0].Content, "45678") {
			t.Fatal("scope", calls, err)
		}
		if calls == 1 {
			return response(200, delta(`{"Query":{"Kind":"period_ends","Start":"2032-03-15","End":"2032-04-30"}}`)+done)
		}
		var r consult.Selection
		if err := json.Unmarshal([]byte(turn.History[calls-2].Result), &r); err != nil || r.BalanceDates == nil || len(r.Facts) > 0 {
			t.Fatal(err)
		}
		v := r.BalanceDates
		want := consult.RoomUnknown{MissingAmount: 1, Undated: 1}
		if calls == 3 {
			want.Debit = 1
		}
		if v.UnknownBreakdown != want || v.Unknown != 1+want.Debit {
			t.Fatal("未確認の件数が照会期限と一致しない", calls, v)
		}
		if calls == 2 {
			if len(v.Ends) != 1 || v.Ends[0].Date != "2032-04-14" || v.EstimatedIncome != 0 || v.BudgetGaps != 1 {
				t.Fatal(v)
			}
			return response(200, delta(`{"Query":{"Kind":"before_paydays","Start":"2032-04-14","End":"2032-04-15"}}`)+done)
		}
		if calls == 3 {
			if len(v.Before) != 1 || v.Before[0].Planned != 30 || v.Before[0].Confidence != "estimated" {
				t.Fatal(v)
			}
			return response(200, delta(`{"Query":{"Kind":"period_cash","Start":"2032-03-15","End":"2032-04-14"}}`)+done)
		}
		if calls != 4 || len(v.Cash) != 1 || v.Cash[0].PlannedClosing != "30" || v.Cash[0].Income != "45" || v.Cash[0].Allocation != "0" || v.BudgetGaps != 1 || strings.Contains(turn.History[2].Result, "Sources") {
			t.Fatal(v)
		}
		risk := v.Cash[0].PlannedRisk
		if risk.Closing == nil || risk.Closing.FirstDate != "2032-03-16" || risk.Additional != 10 || risk.DebitFirst == nil || risk.DebitFirst.Maximum != 15 {
			t.Fatal(risk)
		}
		return response(200, delta(`{"Answer":"家計期間末と見込みの給料日前日は同じ日です。3月16日の日末に10円、17日に出金が先なら15円不足します。予算は未設定です。未確認の支払いがあるため残高は暫定です。"}`)+done)
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return book, nil
	}, c.Next))
	w := visit(h, "/v1/consult/chat", "local", `{"Question":"家計期間末と給料日前日の残高を比較して、最初の期間の資金繰りの内訳も教えて"}`)
	var r consult.Reply
	if w.Code != 200 || calls != 4 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Sources) != 3 || !strings.Contains(r.Sources[1].Detail, "未確認の入出金2件") || !strings.Contains(r.Sources[2].Detail, "未確認の入出金1件") || r.Sources[2].Title != "期間別の資金繰り" || r.Sources[1].Scope != "2032-04-14〜2032-04-15" || len(r.Proposals) != 0 {
		t.Fatal(w.Code, calls, r.Sources)
	}
}

func TestModelBalanceExpenses(t *testing.T) {
	debit, later := int64(-67891), int64(-87654)
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15, Opening: 67000, Facts: []consult.Fact{
		{ID: "private-id", Category: "非公開", Date: "2032-04-14", Yen: &debit, Confidence: "unknown"},
		{ID: "private-next", Category: "非公開", Date: "2032-04-15", Yen: &later, Confidence: "unknown"},
	}}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, "BalanceExpenses") {
			t.Fatal(err)
		}
		raw := body.Input[0].Content
		for _, word := range []string{"非公開", "private-", "67891", "87654", "PendingAmount", "FactQuery", "Deadlines", "照会と試算"} {
			if strings.Contains(raw, word) {
				t.Fatal(calls, word)
			}
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(raw), &turn); err != nil {
			t.Fatal(err)
		}
		switch calls {
		case 1:
			return response(200, delta(`{"Query":{"Kind":"period_ends","Start":"2032-03-15","End":"2032-05-01"}}`)+done)
		case 2:
			var v consult.Selection
			if len(turn.History) != 1 || json.Unmarshal([]byte(turn.History[0].Result), &v) != nil || v.BalanceDates == nil || v.BalanceDates.Through != "2032-04-14" || v.BalanceDates.Unknown != 1 {
				t.Fatal(turn)
			}
			return response(200, delta(fmt.Sprintf(`{"BalanceExpenses":{"Version":%q,"Through":%q}}`, turn.Version, v.BalanceDates.Through))+done)
		case 3:
			var v struct {
				Through           string
				Current, Proposed struct{ Total int64 }
				PendingCount      int
				FirstIncrease     *consult.FundingIncrease
			}
			if len(turn.History) != 2 || turn.History[1].BudgetGapCounts == nil || json.Unmarshal([]byte(turn.History[1].Result), &v) != nil || v.Through != "2032-04-14" || v.Current.Total != 0 || v.Proposed.Total != 891 || v.PendingCount != 1 || v.FirstIncrease == nil || v.FirstIncrease.Extra != 891 {
				t.Fatal(turn)
			}
			return response(200, delta(`{"Answer":"支出の確認が必要です。"}`)+done)
		case 4:
			if len(turn.Previous) != 1 || !strings.Contains(turn.Previous[0], "アプリ内で表示。照会期限は2032-04-14") || strings.Contains(turn.Previous[0], "891円") {
				t.Fatal(turn)
			}
			return response(200, delta(`{"Answer":"ほかの条件を確認します。"}`)+done)
		default:
			t.Fatal("unexpected model call", calls)
			return nil
		}
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("write")
		}
		return book, nil
	}, c.Next))
	ask := func(q string, revision int) consult.Reply {
		t.Helper()
		w := visit(h, "/v1/consult/chat", "local", fmt.Sprintf(`{"Question":%q,"ThreadID":%q,"Revision":%d}`, q, id, revision))
		var r consult.Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Proposals) != 0 {
			t.Fatal(w.Code, w.Body.String())
		}
		return r
	}
	r := ask("次の家計期間末までに保留中の支払いも済ませるなら、手取りをいくら増やす必要がある？", 0)
	if calls != 3 || len(r.Sources) != 2 || len(r.Funding) != 1 || r.Funding[0].PendingAmount != 67891 || !strings.Contains(r.Text, "891円") || r.Disclosure == nil || r.Disclosure.Calls != 3 || r.Disclosure.Results != 2 {
		t.Fatal(calls, r)
	}
	ask("ほかの条件は？", 1)
	if calls != 4 || book.Snapshot().Version != s.Version {
		t.Fatal(calls)
	}
}

func TestModelExpenseTrial(t *testing.T) {
	debit := int64(-6789)
	s := consult.Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15, Opening: 20000, Facts: []consult.Fact{
		{ID: "private-id", Category: "非公開", Date: "2032-04-15", Yen: &debit, Confidence: "confirmed"},
	}}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
	calls := 0
	c.http.Transport = transport(func(req *http.Request) *http.Response {
		calls++
		var body struct {
			Instructions string
			Input        []struct{ Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Input) != 1 || !strings.Contains(body.Instructions, "ExpenseTrial") {
			t.Fatal(err)
		}
		raw := body.Input[0].Content
		for _, word := range []string{"非公開", "private-", "manual/", "Draft", "出金候補", "6789", "FactQuery", "Deadlines", "Days", "Sources", "この支出は保存"} {
			if strings.Contains(raw, word) {
				t.Fatal(calls, word)
			}
		}
		var turn consult.Turn
		if err := json.Unmarshal([]byte(raw), &turn); err != nil {
			t.Fatal(err)
		}
		if calls >= 4 && (strings.Contains(raw, "宿泊") || strings.Contains(raw, "30000") || strings.Contains(raw, "50000") || strings.Contains(raw, "2032-04-05")) {
			t.Fatal("別の質問に試算内容を送信")
		}
		switch calls {
		case 1:
			return response(200, delta(`{"ExpenseTrial":{"Version":"v","Payment":"2032-04-05","Through":"2032-04-14","Yen":50000}}`)+done)
		case 2, 3, 5:
			n := map[int]int{2: 1, 3: 2, 5: 1}[calls]
			var totals struct{ CurrentClosing, ProposedClosing, ProposedRequired int64 }
			want := map[int]int64{2: -30000, 3: -10000, 5: 5000}[calls]
			if len(turn.History) != n || turn.History[n-1].BudgetGapCounts == nil || json.Unmarshal([]byte(turn.History[n-1].Result), &totals) != nil || totals.CurrentClosing != 20000 || totals.ProposedClosing != want || totals.ProposedRequired != max(0, -want) {
				t.Fatal(calls, totals)
			}
			if calls == 2 {
				return response(200, delta(`{"ExpenseTrial":{"Version":"v","Yen":30000}}`)+done)
			}
			return response(200, delta(`{"Answer":"現行の予算を維持した試算です。"}`)+done)
		case 4:
			if !turn.ExpenseAvailable || len(turn.Previous) != 1 {
				t.Fatal(turn)
			}
			return response(200, delta(`{"ExpenseTrial":{"Version":"v","Yen":15000}}`)+done)
		default:
			t.Fatal(calls)
			return nil
		}
	})
	h := c.Wrap(consult.App(func(_ *http.Request, write bool) (*consult.Book, error) {
		if write {
			t.Fatal("write")
		}
		return book, nil
	}, c.Next))
	for i, q := range []string{"4月5日に宿泊費を5万円か3万円払うなら、4月14日まで資金は足りる？", "同じ条件で1万5千円まで下げたらどう？", "1万円なら？"} {
		w := visit(h, "/v1/consult/chat", "local", fmt.Sprintf(`{"Question":%q,"ThreadID":%q,"Revision":%d}`, q, id, i))
		var r consult.Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Proposals) > 0 || r.Disclosure == nil || r.Disclosure.Calls != []int{3, 2, 0}[i] || r.Disclosure.Results != []int{2, 1, 0}[i] || !strings.Contains(r.Text, []string{"-10000円", "から5000円", "から10000円"}[i]) {
			t.Fatal(i, w.Code, w.Body.String())
		}
	}
	if calls != 5 || book.Snapshot().Version != s.Version {
		t.Fatal(calls)
	}
}

func TestSavedHostID(t *testing.T) {
	c := fresh(t)
	dir := filepath.Dir(c.path)
	original := c.Host
	for name, host := range map[string]string{
		"empty":   "urn:uuid:",
		"foreign": "urn:uuid:fixture@example.invalid",
		"suffix":  original + "?account=fixture",
		"newline": original + "\n",
		"version": "urn:uuid:00112233-4455-1677-8899-aabbccddeeff",
		"variant": "urn:uuid:00112233-4455-4677-7899-aabbccddeeff",
	} {
		t.Run(name, func(t *testing.T) {
			data, err := json.Marshal(registration{Host: host})
			if err != nil || os.WriteFile(c.path, data, 0600) != nil {
				t.Fatal("fixture")
			}
			if got, err := Open(dir); got != nil || err != errSession {
				t.Fatal("invalid host accepted")
			}
			if after, err := os.ReadFile(c.path); err != nil || string(after) != string(data) {
				t.Fatal("registration overwritten")
			}
		})
	}
	if err := c.save(registration{Host: original}, false); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir)
	if err != nil || again.Host != original {
		t.Fatal("lost host")
	}
}
