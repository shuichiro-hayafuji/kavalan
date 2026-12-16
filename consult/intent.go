package consult

import (
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type FactIntent = application.FactIntent

type Suggested struct {
	Recurring []PayCorrection `json:",omitempty"`
	Version   string
	Options   []Fact
	Rows      []RowReview
}

// Suggest は検証可能な候補だけを返し、確認用のIDや保存権限を渡さない。
func (s Snapshot) Suggest(intent FactIntent, target string) (Suggested, error) {
	var entries []domain.Entry
	if intent.Update {
		entries = s.projectionEntries()
	}
	resolved, options, err := intent.Resolve(entries, target, s.since(), s.End)
	if err != nil {
		return Suggested{}, err
	}
	answer := Suggested{Version: s.Version}
	if len(options) > 0 {
		for _, option := range options {
			answer.Options = append(answer.Options, Fact(option))
		}
		return answer, nil
	}
	f := Fact(resolved)
	if !intent.Update {
		key, err := identifier()
		if err != nil {
			return Suggested{}, err
		}
		f.ID = "manual/" + key
	}
	c := Candidate{Fact: f, Evidence: Evidence{Source: "本人の説明"}}
	if intent.NetIncome {
		c.Evidence.Source = "本人の説明（手取り額）"
		if intent.Confirm {
			c.Evidence.Source = "本人の説明（手取り額を確定）"
		}
	} else if intent.Confirm {
		c.Evidence.Source = "本人の説明（見込みを確定）"
	}
	rows := []Candidate{c}
	// 同じ費目でも別の予定の可能性がある。入出金の向きが矛盾しない未確認分を本人が選ぶ。
	if !intent.Update && f.Date != "" && f.Yen != nil && *f.Yen != 0 {
		if intent.NetIncome {
			for _, old := range s.Facts {
				if old.Category != f.Category || old.Date != f.Date || old.Confidence != "estimated" || old.Yen == nil || *old.Yen <= 0 ||
					managedID(old.ID) || strings.HasPrefix(old.ID, "csv/") || s.Evidence[old.ID].Included || s.linked[old.ID] != "" {
					continue
				}
				if len(rows) >= 40 {
					return Suggested{}, ErrCandidate
				}
				choice := c
				choice.Fact.ID = old.ID
				rows = append(rows, choice)
			}
		}
		for _, pending := range s.pendingFacts().Rows {
			old := pending.Candidate.Fact
			if old.Category != f.Category {
				continue
			}
			if old.Date != "" && (old.Date != f.Date || old.Yen != nil) {
				continue
			}
			if old.Yen != nil && *old.Yen != 0 && (*old.Yen < 0) != (*f.Yen < 0) {
				continue
			}
			if len(rows) >= 40 {
				return Suggested{}, ErrCandidate
			}
			choice := c
			choice.Fact.ID = old.ID
			rows = append(rows, choice)
		}
	}
	review, _, _, err := s.inspect(Intake{Version: s.Version, Rows: rows})
	if err != nil {
		return Suggested{}, err
	}
	answer.Recurring, err = s.payCorrections(intent)
	if err != nil {
		return Suggested{}, err
	}
	answer.Rows = review.Rows
	return answer, nil
}
