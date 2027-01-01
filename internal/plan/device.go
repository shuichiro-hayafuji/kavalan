package plan

import (
	"context"
	"crypto/rand"
	"sync"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan/skills"
)

// DeviceTrial は模擬連携した1セッション専用。端末の認証情報を受け取らない。
type DeviceTrial struct {
	mu              sync.Mutex
	active, limited bool
	pending         *pendingTurn
}

type deviceTurn struct {
	ID, Instruction string
	Turn            consult.Turn
}

type pendingTurn struct {
	requestID string
	task      deviceTurn
	done      <-chan struct{}
	taken     bool
	reply     chan deviceResult
}

type deviceResult struct {
	raw string
	err error
}

func NewDeviceTrial() *DeviceTrial { return &DeviceTrial{active: true} }

func (d *DeviceTrial) Grant() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.active {
		return 0
	}
	return 1 // 再連携には別の接続を使う。
}

func (d *DeviceTrial) Next(ctx context.Context, grant uint64, turn consult.Turn) (string, error) {
	requestID := consult.ChatRequestID(ctx)
	if requestID == "" {
		return "", consult.ErrStep
	}
	prompt, ok := skills.Chat(turn.InferenceScope())
	if !ok {
		return "", consult.ErrStep
	}
	d.mu.Lock()
	if !d.active || grant != 1 || ctx.Err() != nil {
		d.mu.Unlock()
		return "", consult.ErrUnauthorized
	}
	if d.limited {
		d.mu.Unlock()
		return "", consult.ErrQuota
	}
	if d.pending != nil {
		d.mu.Unlock()
		return "", consult.ErrStale
	}
	p := &pendingTurn{requestID: requestID, task: deviceTurn{rand.Text(), prompt, turn}, done: ctx.Done(), reply: make(chan deviceResult, 1)}
	d.pending = p
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.pending = nil
		d.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case result := <-p.reply:
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		consult.ReportChatRoute(ctx, "demo")
		return result.raw, result.err
	}
}

func (d *DeviceTrial) Take(requestID string) (id, instruction string, turn consult.Turn) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.pending
	if p == nil || p.requestID != requestID || p.taken {
		return "", "", consult.Turn{}
	}
	select {
	case <-p.done:
		return "", "", consult.Turn{}
	default:
	}
	p.taken = true
	return p.task.ID, p.task.Instruction, p.task.Turn
}

// Reply は端末が取得した1回分の結果だけを受け付ける。操作の検査は相談側で行う。
func (d *DeviceTrial) Reply(requestID, id, raw, failure string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.pending
	if p == nil || p.requestID != requestID || !p.taken || id == "" || id != p.task.ID || (raw == "") == (failure == "") {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
	}
	result := deviceResult{raw: raw}
	switch failure {
	case "":
	case "unauthorized":
		d.active = false
		result.err = consult.ErrUnauthorized
	case "quota":
		d.limited = true
		result.err = consult.ErrQuota
	case "unavailable":
		result.err = consult.ErrModel
	default:
		return false
	}
	p.task.ID = ""
	p.reply <- result
	return true
}
