package application

import (
	"errors"
	"sort"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

var ErrChoiceChanged = errors.New("翌週案の前提が変わりました")

type ChoiceInput struct {
	Input                  dayplan.WeekInput
	Revision, Count        int
	Action, Reason, Digest string
	Rule                   *dayplan.WeekRule
}
type ChoiceView struct {
	Revision   int
	Past       []dayplan.WeekChoice
	Rule       *dayplan.WeekRule
	Categories []string
	Advice     *dayplan.WeekAdvice
	Digest     string
}

func (in ChoiceInput) Monday() (time.Time, error) {
	v := in.Input
	start, e := time.Parse(time.DateOnly, v.Start)
	if e != nil || start.Weekday() != time.Monday || v.Start < "0002-01-01" || v.Start >= "9999-01-01" {
		return time.Time{}, dayplan.ErrPlan
	}
	return start, nil
}

func (in ChoiceInput) History(c dayplan.Choices) ChoiceView {
	v := in.Input
	out := ChoiceView{Revision: c.Revision}
	if rule, ok := c.Rules[v.Title]; ok {
		out.Rule = &rule
	}
	for _, record := range c.Records {
		if record.Advice.Input.Start == v.Start {
			out.Past = append(out.Past, record)
		}
	}

	return out
}

func Categories(start time.Time, budget func(string) map[string]int64) []string {
	var categories []string
	seen := map[string]bool{}
	for i := 0; i < 7; i++ {
		for cat := range budget(start.AddDate(0, 0, i).Format(time.DateOnly)) {
			seen[cat] = true
		}
	}
	for cat := range seen {
		categories = append(categories, cat)
	}
	sort.Strings(categories)

	return categories
}

type ChoiceBasis struct {
	Choices         dayplan.Choices
	Preferences     dayplan.Preferences
	Booked, Digests map[string][]string
}

func (basis ChoiceBasis) Propose(v dayplan.WeekInput, budget func(string) map[string]int64) (ChoiceView, error) {
	advice, err := v.Recommend(basis.Preferences, basis.Choices, basis.Booked, budget)
	if err != nil {
		return ChoiceView{}, err
	}
	return ChoiceView{Revision: basis.Choices.Revision, Advice: &advice}, nil
}

// Decide は再計算済みの提案だけを使い、本人が指定した理由と継続範囲を検証する。
func (in ChoiceInput) Decide(view ChoiceView) (dayplan.WeekChoice, error) {
	if view.Advice == nil || view.Advice.Input != in.Input || view.Digest == "" || view.Digest != in.Digest || view.Revision != in.Revision {
		return dayplan.WeekChoice{}, ErrChoiceChanged
	}
	c := dayplan.WeekChoice{Advice: *view.Advice, Action: in.Action, Reason: in.Reason, Count: in.Count, Shared: in.Rule}
	if !c.Valid() {
		return dayplan.WeekChoice{}, dayplan.ErrPlan
	}
	return c, nil
}
