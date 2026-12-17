package domain

import "time"

// Session は回答生成の前後と再取得時に照合する。新規相談だけが版をまだ持たない。
type Session struct {
	Version  string
	Revision uint64
	Expires  time.Time
	Retired  bool
}

func (s Session) Current(now time.Time, version string, revision uint64) bool {
	return !s.Retired && (s.Expires.IsZero() || now.Before(s.Expires)) && s.Revision == revision && (s.Version == version || s.Version == "" && s.Revision == 0)
}

func (s Session) Restorable(now time.Time) bool {
	return s.Version != "" && s.Revision > 0 && !s.Expires.IsZero() && s.Current(now, s.Version, s.Revision)
}

// 再計算は直前の家計版と相談の有効期限の両方に制限する。
func (s Session) CanRecheck(now time.Time, version string, revision uint64, choice int) bool {
	return choice > 0 && s.Restorable(now) && s.Version == version && s.Revision == revision
}
