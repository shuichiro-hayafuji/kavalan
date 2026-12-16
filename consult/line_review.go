package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
)

type Group struct {
	Recurring []PayCorrection `json:",omitempty"`
	Line      int
	Choices   []RowReview
	Problem   string
}
type Groups struct {
	application.ForecastWindow
	AsOf   string
	Groups []Group
}

func CheckedSuggestions(s Snapshot, v application.FactIntent) (Suggested, error) {
	out, e := s.Suggest(v, "")
	if e != nil {
		return Suggested{}, e
	}
	if len(out.Options) > 40 {
		return Suggested{}, application.ErrCandidate
	}
	for _, f := range out.Options {
		if choice, e := s.Suggest(v, f.ID); e == nil {
			out.Rows = append(out.Rows, choice.Rows...)
		} else if v.NextMonthDay != nil {
			return Suggested{}, e
		}
	}
	return out, nil
}

// Candidates は原文から得た意図を同一時点の予定と照合する。台帳には書き込まない。
func (s Snapshot) Candidates(batch input.Batch, items []*input.Fields) (Groups, error) {
	window := s.Window()
	lines, err := batch.Intents(window, items)
	if err != nil {
		return Groups{}, err
	}
	result := Groups{ForecastWindow: window, AsOf: s.AsOf}
	for _, line := range lines {
		g := Group{Line: line.Number}
		e := line.Err
		if e == nil {
			options, err := CheckedSuggestions(s, line.Intent)
			e = err
			g.Choices, g.Recurring = options.Rows, options.Recurring
		}
		g.Problem = input.Problem(e)
		if g.Problem == "" && len(g.Choices) == 0 {
			g.Problem = "予定を特定できません。費目・日付・入出金の向きを確認してください。"
		}
		result.Groups = append(result.Groups, g)
	}

	return result, nil
}
