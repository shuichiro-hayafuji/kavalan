package identity

import (
	"context"
	"net/http"
	"time"
)

// 同じ端末で進行中の相談だけを中断する。確定済みの操作や他端末は対象外。
func (e *entry) stopChats() {
	for _, cancel := range e.chats {
		cancel()
	}
}

// 登録までは s.mu を保持し、推論中は別の要求でログアウトできるようにする。
func (s *Sessions) beginChat(parent context.Context, e *entry, remaining time.Duration) (context.Context, func()) {
	deadline, stop := context.WithTimeoutCause(parent, remaining, ErrDenied)
	ctx, cancel := context.WithCancelCause(deadline)
	if e.chats == nil {
		e.chats = make(map[context.Context]context.CancelFunc)
	}
	e.chats[ctx] = func() { cancel(ErrDenied) }
	return ctx, func() {
		cancel(nil)
		stop()
		s.mu.Lock()
		delete(e.chats, ctx)
		s.mu.Unlock()
	}
}

func (s *Sessions) serveChat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	response := &chatResponse{ResponseWriter: w, ctx: ctx}
	s.next.ServeHTTP(response, r)
	if !response.started && context.Cause(ctx) == ErrDenied {
		response.WriteHeader(http.StatusUnauthorized)
	}
}

// 中断を無視した接続先から遅れて届く回答を端末に返さない。
type chatResponse struct {
	http.ResponseWriter
	ctx             context.Context
	started, denied bool
}

func (w *chatResponse) WriteHeader(code int) {
	if w.started {
		return
	}
	w.started = true
	if context.Cause(w.ctx) == ErrDenied {
		w.denied = true
		w.Header().Set("X-Kavalan-Session", "required")
		w.Header().Del("Content-Length")
		code = http.StatusUnauthorized
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *chatResponse) Write(data []byte) (int, error) {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	if w.denied {
		return 0, w.ctx.Err()
	}
	return w.ResponseWriter.Write(data)
}
