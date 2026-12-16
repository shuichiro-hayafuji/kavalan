//go:build darwin || linux

package msgraph

import "github.com/shuichiro-hayafuji/kavalan/internal/dayplan"

func (q *Queue) Preferences() (dayplan.Preferences, error) {
	var p dayplan.Preferences
	err := q.locked(false, func(j *journal, _ func() error) error {
		p = j.Preferences
		return nil
	})
	return p, err
}
func (q *Queue) SavePreferences(p dayplan.Preferences) (dayplan.Preferences, error) {
	if !p.Valid() {
		return dayplan.Preferences{}, dayplan.ErrPlan
	}
	err := q.locked(false, func(j *journal, save func() error) error {
		if p.Revision != j.Preferences.Revision {
			return ErrConflict
		}
		p.Revision++
		j.Preferences = p
		return save()
	})
	return p, err
}
