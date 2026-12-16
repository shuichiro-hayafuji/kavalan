// Package statement は週次取得の結果だけを取り扱う。家計への反映は本人の確認後に行う。
package statement

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"time"
	"unicode/utf8"
)

type Run struct {
	ID, Service, Alias, From, Through string
	Started                           time.Time
}
type Report struct {
	Run
	Outcome  string
	Finished time.Time
	Saved    *time.Time
	Digest   string
}
type Transfer struct {
	Report Report
	CSV    string
}

var alias = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")

func (r Run) Valid(now time.Time) bool {
	_, a := time.Parse(time.DateOnly, r.From)
	_, b := time.Parse(time.DateOnly, r.Through)
	_, c := hex.DecodeString(r.ID)
	return a == nil && b == nil && r.From <= r.Through && len(r.ID) == 32 && c == nil &&
		alias.MatchString(r.Alias) && !r.Started.IsZero() && !r.Started.After(now) &&
		(r.Service == "smbc" || r.Service == "myjcb" || r.Service == "amex")
}

func (r Run) Source() string {
	if r.Service == "smbc" {
		return "bank/" + r.Alias
	}
	return "card_payment/" + r.Alias
}

func Digest(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

func (t Transfer) Valid(now time.Time) bool {
	r := t.Report
	if !r.Run.Valid(r.Finished) || r.Finished.After(now) {
		return false
	}
	switch r.Outcome {
	case "locked", "auth_required", "auth_failed", "save_failed", "invalid_file":
		return r.Saved == nil && r.Digest == "" && t.CSV == ""
	case "saved":
		return r.Saved != nil && !r.Saved.Before(r.Started) && !r.Saved.After(r.Finished) &&
			len(t.CSV) > 0 && len(t.CSV) <= 256*1024 && utf8.ValidString(t.CSV) && r.Digest == Digest(t.CSV)
	}
	return false
}
