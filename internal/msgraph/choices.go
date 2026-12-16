//go:build darwin || linux

package msgraph

import (
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func (q *Queue) Choices() (dayplan.Choices, error) {
	var c dayplan.Choices
	err := q.locked(false, func(j *journal, _ func() error) error { c = j.Choices; return nil })
	return c, err
}

func (j *journal) saveChoice(revision int, c dayplan.WeekChoice, save func() error) error {
	if !c.Valid() {
		return dayplan.ErrPlan
	}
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
}

type WeekState struct {
	Choices         dayplan.Choices
	Preferences     dayplan.Preferences
	Booked, Digests map[string][]string
}

// WeekDecision は予定、方針と採否をまとめて読む。選択を返す場合のみ同じ版に保存する。
func (q *Queue) WeekDecision(version string, decide func(WeekState) (*dayplan.WeekChoice, error)) error {
	if version == "" {
		return ErrConflict
	}
	fn := func(j *journal, save func() error) error {
		booked := map[string][]string{}
		digests := map[string][]string{}
		for _, r := range j.Days {
			if len(r.Keys) < 1 || len(r.Keys) > 2 || j.Batches[r.Keys[0]] == nil || len(r.Keys) == 2 && j.Batches[r.Keys[1]] == nil {
				return ErrJournal
			}
			d := r.Preview.Date
			digests[d] = append(digests[d], r.Preview.Digest)
			for _, event := range r.Preview.Review.Events {
				booked[d] = append(booked[d], event.Title)
			}
		}
		for date, values := range digests {
			slices.Sort(values)
			slices.Sort(booked[date])
		}
		choice, err := decide(WeekState{Choices: j.Choices, Preferences: j.Preferences, Booked: booked, Digests: digests})
		if err != nil || choice == nil {
			return err
		}
		return j.saveChoice(j.Choices.Revision, *choice, save)
	}
	if q.store != nil {
		return q.storedAt(version, fn)
	}
	return q.locked(false, fn)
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
