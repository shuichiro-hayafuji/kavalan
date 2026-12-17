package domain

import (
	"testing"
	"time"
)

func TestSessionVersionAndExpiry(t *testing.T) {
	now := time.Unix(1000, 0)
	var fresh Session
	if !fresh.Current(now, "v1", 0) || fresh.Restorable(now) {
		t.Fatal("新規")
	}
	s := Session{Version: "v1", Revision: 3, Expires: now.Add(time.Second)}
	if !s.Restorable(now) || !s.CanRecheck(now, "v1", 3, 1) {
		t.Fatal("期限内")
	}
	if s.Current(now, "v2", 3) || s.Current(now, "v1", 2) || s.Restorable(s.Expires) || s.CanRecheck(now, "v2", 3, 1) || s.CanRecheck(now, "v1", 3, 0) {
		t.Fatal("範囲外")
	}
	s.Retired = true
	if s.Current(now, "v1", 3) || s.Restorable(now) {
		t.Fatal("終了済み")
	}
}
