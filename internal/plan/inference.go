package plan

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// リクエストはサーバー側の固定された2経路のみ。モデルがURLや認証を指定することはない。
func (c *Connection) call(ctx context.Context, s session, body []byte) (io.ReadCloser, error) {
	method, path := "GET", "/models"
	if body != nil {
		method, path = "POST", "/responses"
	}
	req, e := http.NewRequestWithContext(ctx, method, resource+path, bytes.NewReader(body))
	if e != nil {
		return nil, errUpstream
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
	}
	res, e := c.http.Do(req)
	if e != nil {
		return nil, errUpstream
	}
	if res.StatusCode == http.StatusOK {
		return res.Body, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		c.mu.Lock()
		if c.active != nil && c.active.browser == s.browser && c.active.token == s.token {
			c.active = nil
		}
		c.mu.Unlock()
		return nil, errSession
	case 429:
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.active == nil || c.active.browser != s.browser || c.active.token != s.token {
			return nil, errSession
		}
		c.active.pause(res.Header.Get("Retry-After"), time.Now())
		return nil, errQuota
	default:
		return nil, errUpstream
	}
}

func (c *Connection) model(ctx context.Context, browser string) (session, error) {
	s, e := c.authorize(ctx, browser)
	if e != nil || s.model != "" {
		return s, e
	}
	body, e := c.call(ctx, s, nil)
	if e != nil {
		return session{}, e
	}
	defer body.Close()
	var catalog struct {
		Models []struct {
			Slug, Visibility string
			Name             string `json:"display_name"`
		} `json:"models"`
	}
	if json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&catalog) != nil {
		return session{}, errUpstream
	}
	for _, m := range catalog.Models {
		if m.Visibility != "list" || m.Name == "" || m.Slug == "" {
			continue
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.active == nil || s.browser != c.active.browser || s.token != c.active.token {
			return session{}, errSession
		}
		if time.Now().Before(c.active.retryAt) {
			return session{}, errQuota
		}
		c.active.model, c.active.name = m.Slug, m.Name
		return *c.active, nil
	}
	return session{}, errUpstream
}

type browserKey struct{}

func (c *Connection) linked(ctx context.Context, browser string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	key, delegated := ctx.Value(simulatorKey{}).(string)
	return c.active != nil && c.active.browser == browser && (!delegated || c.active.sim.valid(key))
}

func (c *Connection) generate(ctx context.Context, prompt string, input string) (string, error) {
	browser, _ := ctx.Value(browserKey{}).(string)
	s, e := c.model(ctx, browser)
	if e != nil {
		return "", e
	}
	payload, e := json.Marshal(map[string]any{"model": s.model, "store": false, "stream": true, "instructions": prompt, "input": []map[string]string{{"role": "user", "content": input}}})
	if e != nil {
		return "", errUpstream
	}
	if !c.linked(ctx, browser) {
		return "", errSession
	}
	body, e := c.call(ctx, s, payload)
	if e != nil {
		return "", e
	}
	defer body.Close()
	result, err := consume(body)
	// 応答を読み終えるまでに連携を解除した場合は、古い回答を渡さない。
	if !c.linked(ctx, browser) {
		return "", errSession
	}
	return result, err
}

func consume(r io.Reader) (string, error) {
	scanner := bufio.NewScanner(io.LimitReader(r, 4<<20))
	scanner.Buffer(make([]byte, 8192), 1<<20)
	var text, data strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data:") {
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimSpace(line[5:]))
			continue
		}
		if line != "" || data.Len() == 0 {
			continue
		}
		var ev struct {
			Type, Delta string
			Response    struct{ Status string }
		}
		if json.Unmarshal([]byte(data.String()), &ev) != nil {
			return "", errUpstream
		}
		data.Reset()
		switch ev.Type {
		case "response.output_text.delta":
			if text.Len()+len(ev.Delta) > 32768 {
				return "", errUpstream
			}
			text.WriteString(ev.Delta)
		case "response.failed", "response.incomplete", "response.refusal.delta", "error":
			return "", errUpstream
		case "response.completed":
			if ev.Response.Status != "completed" || !json.Valid([]byte(text.String())) {
				return "", errUpstream
			}
			return text.String(), nil
		}
	}
	return "", errUpstream
}
