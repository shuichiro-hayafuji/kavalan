//go:build darwin || linux

package msgraph

import "github.com/shuichiro-hayafuji/kavalan/internal/dayplan"

func (q *Queue) Choices() (dayplan.Choices, error) {
	var c dayplan.Choices
	err := q.locked(false, func(j *journal, _ func() error) error { c = j.Choices; return nil })
	return c, err
}

// SaveChoice は記録と明示された方針だけを保存する。外部登録は行わない。
func (q *Queue) SaveChoice(revision int, c dayplan.WeekChoice) error {
	if !c.Valid() {
		return dayplan.ErrPlan
	}
	return q.locked(false, func(j *journal, save func() error) error {
		v := &j.Choices
		if v.Revision != revision {
			return ErrConflict
		}
		v.Records = append(v.Records, c)
		if c.Shared != nil {
			if v.Rules == nil {
				v.Rules = map[string]dayplan.WeekRule{}
			}
			v.Rules[c.Advice.Input.Title] = *c.Shared
		}
		v.Revision++
		return save()
	})
}
func (q *Queue) UpdateWeekRule(revision int, title string, r *dayplan.WeekRule) error {
	return q.locked(false, func(j *journal, save func() error) error {
		v := &j.Choices
		if v.Revision != revision {
			return ErrConflict
		}
		if _, ok := v.Rules[title]; !ok {
			return dayplan.ErrPlan
		}
		if r == nil {
			delete(v.Rules, title)
		} else if r.Valid() {
			v.Rules[title] = *r
		} else {
			return dayplan.ErrPlan
		}
		v.Revision++
		return save()
	})
}
