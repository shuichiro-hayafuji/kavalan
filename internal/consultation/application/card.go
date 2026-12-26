package application

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// SessionCard は本人が相談を選ぶための情報。回答の原文や未採用案は渡さない。
type SessionCard struct {
	ThreadID, Version, Title string
	Revision                 uint64
	ExpiresAt                time.Time
}

func Card(id, version string, turn uint64, expires time.Time, raw string) (SessionCard, error) {
	var h struct{ Question string }
	if len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" || version == "" || turn == 0 || expires.IsZero() || json.Unmarshal([]byte(raw), &h) != nil {
		return SessionCard{}, errors.New("相談を確認できません")
	}
	if len(DaySkills(h.Question)) > 0 {
		h.Question = DailyTitle
	}
	title := []rune(strings.Join(strings.Fields(h.Question), " "))
	if len(title) > 42 {
		title = append(title[:42], '…')
	}
	if len(title) == 0 {
		title = []rune("相談")
	}
	return SessionCard{id, version, string(title), turn, expires.UTC()}, nil
}
