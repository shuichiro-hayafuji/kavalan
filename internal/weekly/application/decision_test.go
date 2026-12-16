package application

import (
	"errors"
	"fmt"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestDecisionEvidence(t *testing.T) {
	input := ChoiceInput{Input: dayplan.WeekInput{Title: "散歩", Start: "2032-03-22", Desired: 2, Minutes: 30, Free: 90}, Action: "accept", Count: 2}
	basis := ChoiceBasis{Digests: map[string][]string{"2032-03-22": {"a"}, "2032-03-28": {"b"}}}
	saves := 0
	failure := errors.New("保存失敗")
	fail := false
	d := Decisions{
		WithBudgets: func(run func(string, func(string) map[string]int64) error) error { return run("v", nil) },
		WithPlans: func(version string, run func(ChoiceBasis) (*dayplan.WeekChoice, error)) error {
			if version != "v" {
				t.Fatal(version)
			}
			choice, err := run(basis)
			if err != nil || choice == nil {
				return err
			}
			if fail {
				return failure
			}
			saves++
			return basis.Choices.Record(basis.Choices.Revision, *choice)
		},
		Digest: func(e DecisionEvidence) (string, error) { return fmt.Sprint(e.Week), nil },
	}
	v, err := d.Evaluate(input, false)
	if err != nil || v.Digest == "" || saves != 0 {
		t.Fatal(v, err)
	}
	input.Digest = v.Digest
	for _, date := range []string{"2032-03-22", "2032-03-28"} {
		before := basis.Digests[date]
		basis.Digests[date] = []string{"変更"}
		if _, err = d.Evaluate(input, true); err != ErrChoiceChanged || saves != 0 {
			t.Fatal(date, err)
		}
		basis.Digests[date] = before
	}
	basis.Digests["2032-03-21"] = []string{"対象外"}
	basis.Digests["2032-03-29"] = []string{"対象外"}
	fail = true
	if _, err = d.Evaluate(input, true); err != failure || saves != 0 || len(basis.Choices.Records) != 0 {
		t.Fatal(err)
	}
	fail = false
	if _, err = d.Evaluate(input, true); err != nil || saves != 1 || len(basis.Choices.Records) != 1 {
		t.Fatal(err)
	}
	if _, err = d.Evaluate(input, true); err != ErrChoiceChanged || saves != 1 {
		t.Fatal(err)
	}
}
