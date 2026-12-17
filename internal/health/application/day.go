package application

import (
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

// DayEdit は写真本体や通信方法に依存しない。画像の検査結果だけを使う。
type DayEdit struct {
	domain.Measurement
	Reflection *string
	Goal       *domain.HealthGoal
	Photo      bool
}

func (d DayEdit) ValidRequest(id string, size int) bool {
	return domain.ValidDay(d.Date) && strings.TrimSpace(id) != "" && len(id) <= 128 && size >= 0 && size <= 6<<20
}

// CheckPhoto は展開前と保存直前の両方で照合する。
func (d DayEdit) CheckPhoto(duplicate bool) error {
	if !d.Photo || d.Grams != 0 || d.OriginalDate != "" || d.Reflection != nil || d.Goal != nil {
		return domain.ErrCandidate
	}
	if duplicate {
		return domain.ErrOccupied
	}
	return nil
}

func (d DayEdit) Check(weights map[string]int, verified, duplicate bool) error {
	if !domain.ValidDay(d.Date) {
		return domain.ErrCandidate
	}
	if d.Photo {
		if !verified {
			return domain.ErrCandidate
		}
		return d.CheckPhoto(duplicate)
	}
	if d.Reflection != nil {
		date, _ := time.Parse(time.DateOnly, d.Date)
		if date.Weekday() != time.Monday || d.Goal != nil || d.Grams != 0 || d.OriginalDate != "" || strings.ContainsRune(*d.Reflection, 0) {
			return domain.ErrCandidate
		}
		count := 0
		for range *d.Reflection {
			count++
			if count > 1000 {
				return domain.ErrCandidate
			}
		}
		return nil
	}
	if d.Goal != nil {
		if d.Grams != 0 || d.OriginalDate != "" || !d.Goal.Valid() {
			return domain.ErrCandidate
		}
		return nil
	}
	return d.Measurement.Check(weights)
}

func HealthDate(date string) (time.Time, error) {
	at, err := time.Parse(time.DateOnly, date)
	if err != nil || date < "0002-01-01" || date > "9998-12-31" {
		return time.Time{}, domain.ErrCandidate
	}
	return at, nil
}

type DayStatus uint8

const (
	NewEdit DayStatus = iota
	Repeated
	Conflict
	Stale
)

func CheckRevision(current, expected int, known, replay, same bool) DayStatus {
	if known {
		if replay || !same {
			return Conflict
		}
		return Repeated
	}
	if current != expected {
		return Stale
	}
	return NewEdit
}
