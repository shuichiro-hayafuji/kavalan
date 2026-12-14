package dayplan

import (
	"strings"
	"time"
	"unicode/utf8"
)

type WeekInput struct {
	Start, Title, Category                 string
	Desired, Minutes, Free, WeekendMorning int
	Cost                                   int64
}
type WeekRule struct {
	Reason, From, Through, Window string
	Limit                         int
}
type WeekAdvice struct {
	Input                                                  WeekInput
	End                                                    string
	Existing, Other, Paused, Available, Maximum, Suggested int
	Remaining                                              *int64
	Rule                                                   *WeekRule
	Missing                                                string
}
type WeekChoice struct {
	Advice         WeekAdvice
	Action, Reason string
	Count          int
	Shared         *WeekRule
}
type Choices struct {
	Revision int
	Records  []WeekChoice
	Rules    map[string]WeekRule
}

func (v WeekInput) Valid() bool {
	d, e := time.Parse(time.DateOnly, v.Start)
	return e == nil && d.Weekday() == time.Monday && v.Start >= "0002-01-01" && v.Start < "9999-01-01" && strings.TrimSpace(v.Title) == v.Title && v.Title != "" && utf8.RuneCountInString(v.Title) <= 200 && !strings.ContainsAny(v.Title, "\r\n\x00") && v.Desired >= 1 && v.Desired <= 7 && v.Minutes > 0 && v.Minutes <= 1440 && v.Free >= 0 && v.Free <= 10080 && v.WeekendMorning >= 0 && v.WeekendMorning <= min(1440, v.Free) && v.Cost >= 0 && v.Cost <= 999999999 && (v.Cost == 0) == (v.Category == "")
}

func (r WeekRule) Valid() bool {
	return strings.TrimSpace(r.Reason) != "" && utf8.RuneCountInString(r.Reason) <= 500 && dateOK(r.From) && (r.Through == "" || dateOK(r.Through) && r.From <= r.Through) && r.Limit >= 0 && r.Limit <= 7 && (r.Window == "any" || r.Window == "avoid" || r.Window == "only")
}

// Recommend は既存の予定を除いた本人申告の空き時間を使い、追加回数だけを求める。
func (v WeekInput) Recommend(p Preferences, choices Choices, booked map[string][]string, budget func(string) map[string]int64) (WeekAdvice, error) {
	if !v.Valid() || !p.Valid() {
		return WeekAdvice{}, ErrPlan
	}
	start, _ := time.Parse(time.DateOnly, v.Start)
	a := WeekAdvice{Input: v, End: start.AddDate(0, 0, 6).Format(time.DateOnly), Available: v.Free}
	limit := v.Desired
	if r, ok := choices.Rules[v.Title]; ok && r.From <= a.End && (r.Through == "" || r.Through >= v.Start) {
		a.Rule = &r
		if r.From > v.Start || r.Through != "" && r.Through < a.End {
			a.Missing = "週の途中で方針が変わります。対象期間を確認してください。"
		}
		limit = min(limit, r.Limit)
		if r.Window == "avoid" {
			a.Available -= v.WeekendMorning
		}
		if r.Window == "only" {
			a.Available = v.WeekendMorning
		}
	}
	days := 0
	for i := 0; i < 7; i++ {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		taken := false
		for _, title := range booked[date] {
			if title == v.Title {
				a.Existing++
				taken = true
			} else {
				a.Other++
			}
		}
		paused := false
		for _, r := range p.Rules {
			if r.Title == v.Title && r.Start <= date && (r.End == "" || r.End >= date) {
				paused = r.Mode == Pause
			}
		}
		if paused {
			a.Paused++
		}
		if paused || taken || a.Rule != nil && a.Rule.Window == "only" && i < 5 {
			continue
		}
		days++
		if v.Cost > 0 {
			amount, ok := budget(date)[v.Category]
			if !ok {
				a.Missing = "対象日の予算を特定できません。費目と期間を確認してください。"
				continue
			}
			if a.Remaining == nil || amount < *a.Remaining {
				a.Remaining = &amount
			}
		}
	}
	a.Maximum = min(days, a.Available/v.Minutes, max(0, 7-a.Existing))
	if a.Remaining != nil {
		a.Maximum = min(a.Maximum, int(max(0, *a.Remaining)/v.Cost))
	}
	if a.Missing != "" {
		a.Maximum = 0
	}
	if a.Rule != nil {
		a.Maximum = min(a.Maximum, max(0, a.Rule.Limit-a.Existing))
	}
	a.Suggested = min(a.Maximum, max(0, limit-a.Existing))
	return a, nil
}

func (c WeekChoice) Valid() bool {
	a := c.Advice
	if !a.Input.Valid() || utf8.RuneCountInString(c.Reason) > 500 {
		return false
	}
	if c.Shared != nil && (!c.Shared.Valid() || c.Shared.Reason != c.Reason || c.Shared.From != a.Input.Start) {
		return false
	}
	switch c.Action {
	case "skip":
		return c.Count == 0
	case "accept":
		return a.Suggested > 0 && c.Count == a.Suggested
	case "edit":
		return c.Count > 0 && c.Count <= a.Maximum && c.Count != a.Suggested
	}
	return false
}
