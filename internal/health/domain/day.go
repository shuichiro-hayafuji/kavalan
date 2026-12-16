package domain

import (
	"errors"
	"time"
)

var ErrOccupied = errors.New("測定日に記録があります")

func ValidDay(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && day >= "0001-01-01"
}

type Measurement struct {
	Date, OriginalDate string
	Grams              int
}

func (m Measurement) Check(weights map[string]int) error {
	if !ValidDay(m.Date) || m.Grams < 1 || m.Grams > 999999 {
		return ErrCandidate
	}
	if m.OriginalDate != "" && (!ValidDay(m.OriginalDate) || weights[m.OriginalDate] == 0) {
		return ErrCandidate
	}
	if m.Date != m.OriginalDate && weights[m.Date] != 0 {
		return ErrOccupied
	}
	return nil
}

func (m Measurement) Apply(weights map[string]int) {
	delete(weights, m.OriginalDate)
	weights[m.Date] = m.Grams
}

func ValidPhoto(kind string, width, height int) bool {
	return (kind == "png" || kind == "jpeg") && width > 0 && height > 0 && width <= 20000000/height
}
