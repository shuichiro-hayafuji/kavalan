package identity

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// Owner はサーバー起動時の設定。ログイン要求で保存先や本人を選択させない。
type Owner struct {
	Host, Subject, WebClient, IOSClient string
}

var clientID = regexp.MustCompile(`^[0-9]+-[a-z0-9-]+\.apps\.googleusercontent\.com$`)
var serverName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
var subjectID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)

func (o Owner) valid() bool {
	return len(o.Host) <= 253 && serverName.MatchString(o.Host) &&
		!strings.HasSuffix(o.Host, ".local") && !strings.HasSuffix(o.Host, ".localhost") &&
		subjectID.MatchString(o.Subject) &&
		clientID.MatchString(o.WebClient) && clientID.MatchString(o.IOSClient) && o.WebClient != o.IOSClient
}

// LedgerID は発行者と登録済みのsubから作る内部UUID。クライアントID更新後も同じ台帳を使う。
func (o Owner) LedgerID() (string, error) {
	if !o.valid() {
		return "", ErrDenied
	}
	h := sha256.Sum256([]byte(issuer + "\x00" + o.Subject))
	h[6] = h[6]&15 | 0x80
	h[8] = h[8]&63 | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:16]), nil
}

func (o Owner) Sessions(next http.Handler) (*Sessions, error) {
	if !o.valid() {
		return nil, ErrDenied
	}
	return o.sessions(next, localKeys(keySocket))
}

func (o Owner) sessions(next http.Handler, keys http.RoundTripper) (*Sessions, error) {
	web, err := newGoogle(o.Subject, o.WebClient, o.WebClient, keys)
	if err != nil {
		return nil, err
	}
	ios, err := newGoogle(o.Subject, o.WebClient, o.IOSClient, keys)
	if err != nil {
		return nil, err
	}
	return NewSessions(o.Host, web, ios, next)
}
