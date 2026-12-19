package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

type graphAttempt struct {
	same    func(context.Context) bool
	attempt *identity.MicrosoftAttempt
}

// authorize は本人の明示操作だけを扱う。最初は保存先の読み取りに限定する。
func (l *graphLink) authorize(w http.ResponseWriter, r *http.Request) {
	if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	ctx := r.Context()
	same := identity.MicrosoftSession(ctx)
	if same == nil {
		w.WriteHeader(401)
		return
	}
	if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(400)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10))
	dec.DisallowUnknownFields()
	var input *struct{ State, Code string }
	if dec.Decode(&input) != nil || input == nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	switch r.URL.Path {
	case "/v1/day/microsoft/start", "/v1/day/microsoft/disconnect":
		if input.State != "" || input.Code != "" {
			w.WriteHeader(400)
			return
		}
		l.mu.Lock()
		if ctx.Err() != nil {
			l.mu.Unlock()
			w.WriteHeader(401)
			return
		}
		l.install(graphAccess{})
		if r.URL.Path == "/v1/day/microsoft/disconnect" {
			l.mu.Unlock()
			w.WriteHeader(204)
			return
		}
		location, attempt := l.binding.flow.Start(false, false)
		l.pending = &graphAttempt{same, attempt}
		l.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct{ URL string }{location})
	case "/v1/day/microsoft/finish":
		l.mu.Lock()
		pending, generation := l.pending, l.generation
		if pending == nil || !pending.same(ctx) || !pending.attempt.Matches(input.State) {
			l.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		l.pending = nil
		l.mu.Unlock()
		sub, token, err := pending.attempt.Finish(ctx, input.State, input.Code)
		if err != nil || !l.acceptGrant(ctx, generation, sub, token) {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
	}
}
