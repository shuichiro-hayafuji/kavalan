package identity

import (
	"context"
	"net/http"
	"time"
)

// 同じセッションで進行中の処理だけを中断する。確定済みの操作や他端末は対象外。
func (e *entry) stopWork() {
	for _, cancel := range e.work {
		cancel()
	}
}

// 登録までは s.mu を保持し、外部通信中も別の要求でログアウトできるようにする。
func (s *Sessions) beginWork(parent context.Context, e *entry, remaining time.Duration) (context.Context, func()) {
	deadline, stop := context.WithTimeoutCause(parent, remaining, ErrDenied)
	ctx, cancel := context.WithCancelCause(deadline)
	if e.work == nil {
		e.work = make(map[context.Context]context.CancelFunc)
	}
	e.work[ctx] = func() { cancel(ErrDenied) }
	return ctx, func() {
		cancel(nil)
		stop()
		s.mu.Lock()
		delete(e.work, ctx)
		s.mu.Unlock()
	}
}

func (s *Sessions) serveProtected(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	response := &sessionResponse{ResponseWriter: w, ctx: ctx}
	s.next.ServeHTTP(response, r)
	if !response.started && context.Cause(ctx) == ErrDenied {
		response.WriteHeader(http.StatusUnauthorized)
	}
}

// 中断を無視した接続先から遅れて届く応答を端末に返さない。
type sessionResponse struct {
	http.ResponseWriter
	ctx             context.Context
	started, denied bool
}

func (w *sessionResponse) WriteHeader(code int) {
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
func (w *sessionResponse) Write(data []byte) (int, error) {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	if w.denied || context.Cause(w.ctx) == ErrDenied {
		return 0, w.ctx.Err()
	}
	return w.ResponseWriter.Write(data)
}
