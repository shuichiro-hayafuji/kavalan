package domain

import "time"

// RecheckUntil は家計更新直前の試算だけに適用する。元の相談の期限を延長しない。
func RecheckUntil(updated, sessionEnd time.Time) time.Time {
	end := updated.Add(15 * time.Minute)
	if !sessionEnd.IsZero() && sessionEnd.Before(end) {
		return sessionEnd
	}
	return end
}
