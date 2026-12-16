package recovery

import (
	"context"
	"sync"
	"time"
)

const (
	recoveryWindow = 24 * time.Hour
	retryDelay     = 15 * time.Minute
	attemptLimit   = 30 * time.Minute
)

var japan = time.FixedZone("JST", 9*60*60)

// BackupStatus は処理中も直近の検証済みの取得時刻から判定する。
// Gap は前回の更新時に24時間を超えた場合、次の正常な更新まで残す。
type BackupStatus struct {
	Captured, Deadline, Next                time.Time
	Running, Missing, Expired, Warning, Gap bool
}

// Watch は単一プロセス内で実行を直列化する。ゼロ値は初回取得待ち。
type Watch struct {
	mu                       sync.Mutex
	captured, retry          time.Time
	running, gap, safetySlot bool
}

// ResumeWatch には独立保管したハッシュから照合済みの最新世代を渡す。
func ResumeWatch(now time.Time, p Point) (*Watch, error) {
	if !p.completeAt(now) {
		return nil, ErrIncomplete
	}
	return &Watch{captured: p.Captured}, nil
}

// EnableSafetySlot は午前2時の定時取得に加えて午前0時30分にも取得する。
func (w *Watch) EnableSafetySlot() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.safetySlot = true
}

func nextSlot(captured time.Time, safety bool) time.Time {
	y, m, d := captured.In(japan).Date()
	slot := time.Date(y, m, d, 2, 0, 0, 0, japan)
	if !slot.After(captured) {
		slot = slot.AddDate(0, 0, 1)
	}
	if early := slot.Add(-90 * time.Minute); safety && early.After(captured) {
		return early
	}
	return slot
}

func (w *Watch) Status(now time.Time) BackupStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status(now)
}

func (w *Watch) status(now time.Time) BackupStatus {
	s := BackupStatus{Captured: w.captured, Running: w.running, Gap: w.gap, Missing: w.captured.IsZero() || w.captured.After(now), Next: now}
	if !s.Missing {
		s.Deadline = w.captured.Add(recoveryWindow)
		s.Expired = now.After(s.Deadline)
		s.Next = nextSlot(w.captured, w.safetySlot)
	}
	if w.retry.After(s.Next) {
		s.Next = w.retry
	}
	s.Warning = s.Missing || !w.retry.IsZero() ||
		now.After(s.Next.Add(attemptLimit)) ||
		!now.Add(attemptLimit+retryDelay).Before(s.Deadline)
	return s
}

// Capture はダンプ、写真、管理情報を照合し、ハッシュの独立保管まで
// 成功した場合だけ復元点を返す。中断要求に応じて処理を終了する。
type Capture func(context.Context) (Point, error)

// Tick は起動時と定期監視時に呼ぶ。失敗した場合も監視を継続する。
func (w *Watch) Tick(ctx context.Context, clock func() time.Time, capture Capture) (bool, error) {
	if clock == nil || capture == nil {
		return false, ErrIncomplete
	}
	w.mu.Lock()
	start := clock()
	if start.IsZero() || w.captured.After(start) {
		w.mu.Unlock()
		return false, ErrIncomplete
	}
	if w.running || start.Before(w.status(start).Next) {
		w.mu.Unlock()
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		w.mu.Unlock()
		return false, err
	}
	w.running = true
	w.mu.Unlock()

	attempt, cancel := context.WithTimeout(ctx, attemptLimit)
	defer cancel()
	p, err := capture(attempt)
	end := clock()
	if err == nil {
		err = attempt.Err()
	}
	if err == nil && (end.Sub(start) > attemptLimit || p.Captured.Before(start) || !p.completeAt(end)) {
		err = ErrIncomplete
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running = false
	if err != nil {
		w.retry = end.Add(retryDelay)
		return true, err
	}
	w.gap = !w.captured.IsZero() && end.After(w.captured.Add(recoveryWindow))
	w.captured = p.Captured
	w.retry = time.Time{}
	return true, nil
}
