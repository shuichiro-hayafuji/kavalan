package application

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

// DecisionEvidence は提案の再照合に必要な情報だけを対象週に絞る。
// 既存の端末が持つ確認値を使えるよう、項目順と項目名を保つ。
type DecisionEvidence struct {
	View        ChoiceView
	Version     string
	Preferences int
	Week        [7][]string
}

type Decisions struct {
	WithBudgets func(func(string, func(string) map[string]int64) error) error
	WithPlans   func(string, func(ChoiceBasis) (*dayplan.WeekChoice, error)) error
	Digest      func(DecisionEvidence) (string, error)
}

// Evaluate は家計と予定の同じ版で提案し、保存時には本人に提示した根拠を照合する。
func (d Decisions) Evaluate(in ChoiceInput, save bool) (ChoiceView, error) {
	var out ChoiceView
	start, err := in.Monday()
	if err != nil {
		return out, err
	}
	err = d.WithBudgets(func(version string, budget func(string) map[string]int64) error {
		return d.WithPlans(version, func(basis ChoiceBasis) (*dayplan.WeekChoice, error) {
			view, err := basis.Propose(in.Input, budget)
			if err != nil {
				return nil, err
			}
			evidence := DecisionEvidence{View: view, Version: version, Preferences: basis.Preferences.Revision}
			for i := range evidence.Week {
				evidence.Week[i] = basis.Digests[start.AddDate(0, 0, i).Format(time.DateOnly)]
			}
			view.Digest, err = d.Digest(evidence)
			if err != nil {
				return nil, err
			}
			out = view
			if !save {
				return nil, nil
			}
			selected, err := in.Decide(view)
			if err != nil {
				return nil, err
			}
			return &selected, nil
		})
	})
	return out, err
}
