package application

import (
	"errors"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

var ErrUnavailable = errors.New("週の記録を取得できません")

type Reader struct {
	Week  func(date, detail string) (WeekReview, error)
	Plans func() ([]dayplan.RecordedDay, error)
}

// Review は記録を読むだけで、振り返りを保存する権限を持たない。
func (r Reader) Review(date, detail string) (View, error) {
	w, err := r.Week(date, detail)
	if err != nil {
		return View{}, ErrReview
	}
	days, err := r.Plans()
	if err != nil {
		return View{}, ErrUnavailable
	}
	v, err := w.WithPlans(days, detail)
	if err != nil {
		return View{}, ErrUnavailable
	}
	return v, nil
}

type Reflection struct {
	OperationID string
	Revision    int
	Text        string
}

// Reflect は対象週の全領域を読めたときだけ、本人のメモを週初日に保存する。
func (r Reader) Reflect(date, detail string, note Reflection, save func(string, Reflection) error) (View, error) {
	v, err := r.Review(date, detail)
	if err != nil {
		return View{}, err
	}
	if err = save(v.Start, note); err != nil {
		return View{}, err
	}
	updated, err := r.Week(date, detail)
	if err != nil {
		return View{}, ErrUnavailable
	}
	v.WeekReview = updated
	return v, nil
}
