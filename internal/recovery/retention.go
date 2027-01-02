package recovery

import (
	"sort"
	"time"
)

// OwnerRetentionDays はDBと同じ復元点に含まれる写真の保護期間。障害時の復元点の期限とは別に扱う。
const OwnerRetentionDays = 3

// ProtectedPhotos は現行の写真と保持中の復元点から参照する全世代を返す。
// 引数のpointsは照合済みのものに限る。実ファイルの削除は行わない。
func ProtectedPhotos(now time.Time, keep time.Duration, current map[string]Digest, points []Point) (map[Digest]bool, error) {
	if now.IsZero() || keep < recoveryWindow || current == nil {
		return nil, ErrIncomplete
	}
	protected := make(map[Digest]bool)
	include := func(photos map[string]Digest) bool {
		for id, hash := range photos {
			if id == "" || hash == (Digest{}) {
				return false
			}
			protected[hash] = true
		}
		return true
	}
	if !include(current) {
		return nil, ErrPhoto
	}
	fresh := false
	for _, p := range points {
		if !p.completeAt(now) {
			return nil, ErrIncomplete
		}
		age := now.Sub(p.Captured)
		if age <= recoveryWindow {
			fresh = true
		}
		if age < keep && !include(p.Inventory.Photos) {
			return nil, ErrPhoto
		}
	}
	if !fresh {
		return nil, ErrExpired
	}
	return protected, nil
}

// Gaps は現存する最古の退避完了までの記録不足と、それ以降の空白を区別する。
type Gaps struct {
	BeforeFirst, AfterFirst time.Duration
}

// CoverageGaps は障害時点で取得から24時間以内の復元点が使えたと
// 確認できない時間を、照合済みの全世代から求める。
func CoverageGaps(now time.Time, lookback time.Duration, points []Point) (Gaps, error) {
	if now.IsZero() || lookback <= 0 {
		return Gaps{}, ErrIncomplete
	}
	times := make([]Verification, 0, len(points))
	for _, p := range points {
		if !p.completeAt(now) {
			return Gaps{}, ErrIncomplete
		}
		times = append(times, Verification{Captured: p.Captured, Completed: p.Completed})
	}
	return VerificationGaps(now, lookback, times)
}

// Verification は保存先で読み戻しを終えた時刻と元の取得時刻だけを残す。
type Verification struct{ Captured, Completed time.Time }

func VerificationGaps(now time.Time, lookback time.Duration, points []Verification) (Gaps, error) {
	if now.IsZero() || lookback <= 0 {
		return Gaps{}, ErrIncomplete
	}
	type interval struct{ start, end time.Time }
	var windows []interval
	first := now
	for _, p := range points {
		if p.Captured.IsZero() || p.Completed.Before(p.Captured) || p.Completed.After(now) {
			return Gaps{}, ErrIncomplete
		}
		if p.Completed.Before(first) {
			first = p.Completed
		}
		end := p.Captured.Add(recoveryWindow)
		if end.After(now) {
			end = now
		}
		if p.Completed.Before(end) {
			windows = append(windows, interval{p.Completed, end})
		}
	}
	sort.Slice(windows, func(i, j int) bool { return windows[i].start.Before(windows[j].start) })
	cursor := now.Add(-lookback)
	var gap Gaps
	if first.After(cursor) {
		gap.BeforeFirst = first.Sub(cursor)
		cursor = first
	}
	for _, w := range windows {
		if !w.end.After(cursor) {
			continue
		}
		if w.start.After(cursor) {
			gap.AfterFirst += w.start.Sub(cursor)
		}
		cursor = w.end
	}
	gap.AfterFirst += now.Sub(cursor)
	return gap, nil
}

// ExpiryCandidate は最新世代の読戻しに成功した時点でのみ呼び出す。
// 次の定時を過ぎても新しい世代がなければ、前回分が24時間以内でも整理を保留する。
func ExpiryCandidate(now time.Time, latest, candidate Point) (bool, error) {
	if now.IsZero() || !latest.completeAt(now) || !candidate.completeAt(now) || candidate.Captured.After(latest.Captured) {
		return false, ErrIncomplete
	}
	if now.Sub(latest.Captured) > recoveryWindow || !now.Before(nextSlot(latest.Captured, false)) {
		return false, ErrExpired
	}
	return now.Sub(candidate.Captured) >= OwnerRetentionDays*24*time.Hour, nil
}
