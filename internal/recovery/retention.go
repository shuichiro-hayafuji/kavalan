package recovery

import (
	"sort"
	"time"
)

// OwnerRetentionDays はDBと同じ復元点に含まれる写真の保護期間。障害時の復元点の期限とは別に扱う。
const OwnerRetentionDays = 7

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
		if age <= keep && !include(p.Inventory.Photos) {
			return nil, ErrPhoto
		}
	}
	if !fresh {
		return nil, ErrExpired
	}
	return protected, nil
}

// UnverifiedDuration は照合済みの全世代から、障害時点で24時間以内の
// 復元点が使えたと確認できない時間を求める。取得開始前の期間も含む。
func UnverifiedDuration(now time.Time, lookback time.Duration, points []Point) (time.Duration, error) {
	if now.IsZero() || lookback <= 0 {
		return 0, ErrIncomplete
	}
	type interval struct{ start, end time.Time }
	var windows []interval
	for _, p := range points {
		if !p.completeAt(now) {
			return 0, ErrIncomplete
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
	var gap time.Duration
	for _, w := range windows {
		if !w.end.After(cursor) {
			continue
		}
		if w.start.After(cursor) {
			gap += w.start.Sub(cursor)
		}
		cursor = w.end
	}
	return gap + now.Sub(cursor), nil
}
