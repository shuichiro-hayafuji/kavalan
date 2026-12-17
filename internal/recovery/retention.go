package recovery

import "time"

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
