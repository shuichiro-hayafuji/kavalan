package application

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"testing"
)

func TestRuleRevisionWithoutTransport(t *testing.T) {
	rule := dayplan.WeekRule{From: "2032-03-01", Window: "avoid", Reason: "朝は休む", Limit: 1}
	choices := dayplan.Choices{Revision: 3, Rules: map[string]dayplan.WeekRule{"散歩": rule}}
	updates := 0
	d := Decisions{ReadChoices: func() (dayplan.Choices, error) { return choices, nil }, UpdateRule: func(rev int, title string, v *dayplan.WeekRule) error {
		updates++
		return choices.ReviseRule(rev, title, v)
	}}
	in := ChoiceInput{Input: dayplan.WeekInput{Start: rule.From, Title: "散歩"}, Revision: 3}
	before, err := d.History(in)
	if err != nil || before.Rule == nil || updates != 0 {
		t.Fatal(before, err)
	}
	result, err := d.ReviseRule(in)
	if err != nil || result.Revision != 4 || updates != 1 {
		t.Fatal(result, err)
	}
	if _, err = d.ReviseRule(in); err != ErrChoiceChanged || updates != 1 {
		t.Fatal("旧版", err)
	}
	if after, err := d.History(in); err != nil || after.Rule != nil || before.Rule.Reason != rule.Reason {
		t.Fatal(after, err)
	}
}
