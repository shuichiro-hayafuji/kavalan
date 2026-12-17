package plan

import (
	"net/http"
	"strconv"
	"time"
)

// 呼び出し側で接続をロックする。遅れて届いた応答で待機期限を短縮しない。
func (s *session) pause(header string, now time.Time) {
	until := now.Add(time.Minute)
	if seconds, e := strconv.ParseUint(header, 10, 32); e == nil {
		until = now.Add(time.Duration(seconds) * time.Second)
	} else if date, e := http.ParseTime(header); e == nil {
		until = date
	}
	if until.After(s.retryAt) {
		s.retryAt = until
	}
}
