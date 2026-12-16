// Package application は予定とタスクの確認・反映を扱う。
package application

import "github.com/shuichiro-hayafuji/kavalan/internal/dayplan"

type Draft struct {
	Day         dayplan.Day
	History     dayplan.History
	Preferences dayplan.Preferences
	Selected    []string
	Edits       *[]dayplan.Placement
	Sources     map[string][]dayplan.Source
	Keep        map[string]bool
}
type Candidate struct {
	Plan    dayplan.Plan
	Review  dayplan.Review
	Applied []dayplan.Preference
}

func (d Draft) Preview() (Candidate, error) {
	day, applied, err := d.Preferences.Apply(d.Day)
	if err != nil {
		return Candidate{}, err
	}
	initial, err := day.Propose(nil, d.History)
	if err != nil {
		return Candidate{}, err
	}
	var final dayplan.Plan
	if d.Edits == nil {
		final, err = day.Propose(d.Selected, d.History)
	} else {
		final, err = day.Revise(d.Selected, *d.Edits, d.History)
	}
	if err != nil {
		return Candidate{}, err
	}
	review, err := dayplan.ReviewChanges(initial, final, d.Sources, d.Keep)
	if err != nil {
		return Candidate{}, err
	}

	return Candidate{Plan: final, Review: review, Applied: applied}, nil
}

// Confirmation は同一内容の再送のみを許し、初回は提案後の方針変更も検査する。
func Confirmation(expected, current string, prior *string, preferencesMatch bool) (accepted, replay bool) {
	if expected == "" || expected != current {
		return false, false
	}
	if prior != nil {
		return *prior == expected, *prior == expected
	}
	return preferencesMatch, false
}
