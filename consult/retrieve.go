package consult

import (
	"context"
	"encoding/json"
	"regexp"
	"time"
)

type replyLookup struct {
	ThreadID, RequestID, Version string
	Revision                     uint64
}

var validRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{20,80}$`)

type chatRequestKey struct{}

// ChatRequestID は端末への受け渡しに使う。モデルに送るTurnには含めない。
func ChatRequestID(ctx context.Context) string {
	id, _ := ctx.Value(chatRequestKey{}).(string)
	return id
}

type recentReply struct {
	id      string
	data    json.RawMessage
	expires time.Time
	timer   *time.Timer
}

// 呼び出し側で相談をロックする。新しい回答ができた時点で前の回答は復元対象から外す。
func (t *Thread) forgetReply() {
	if t.recent != nil {
		t.recent.timer.Stop()
		t.recent = nil
	}
}

func (t *Thread) rememberReply(id string, r Reply) {
	data, e := json.Marshal(r)
	if e != nil || len(data) > 2<<20 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.current(r.Version, r.Revision) {
		return
	}
	t.forgetReply()
	const ttl = 15 * time.Minute
	saved := &recentReply{id: id, data: data, expires: time.Now().Add(ttl)}
	t.recent = saved
	saved.timer = time.AfterFunc(ttl, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.recent == saved {
			t.recent = nil
		}
	})
}

func (t *Thread) retrieve(q replyLookup) json.RawMessage {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.recent
	if !t.current(q.Version, q.Revision) || r == nil || r.id != q.RequestID || !time.Now().Before(r.expires) {
		return nil
	}
	return r.data
}
