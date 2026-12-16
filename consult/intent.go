package consult

import (
	"strings"
	"time"
)

// FactIntent は説明から抽出した一件の入力意図。本人が対象を選ぶまでIDは付けない。
type FactIntent struct {
	// 元の日付を省いた翌月指定。0なら変更前と同じ日を使う。
	NextMonthDay                 *int
	NetIncome, DebitOnly         bool
	Category, OriginalDate, Date string
	Yen                          *int64
	Update, Confirm              bool
}
type Suggested struct {
	Recurring []PayCorrection `json:",omitempty"`
	Version   string
	Options   []Fact
	Rows      []RowReview
}

// Suggest は検証可能な候補だけを返し、確認用のIDや保存権限を渡さない。
func (s Snapshot) Suggest(intent FactIntent, target string) (Suggested, error) {
	if intent.DebitOnly && (!intent.Update || intent.Confirm || intent.NetIncome || intent.Yen != nil) {
		return Suggested{}, ErrCandidate
	}
	if intent.NextMonthDay != nil && (!intent.Update || intent.Confirm || intent.NetIncome || intent.Yen != nil || intent.Date != "" || intent.OriginalDate != "" || *intent.NextMonthDay < 0 || *intent.NextMonthDay > 31) {
		return Suggested{}, ErrCandidate
	}
	if intent.Confirm && (!intent.Update || intent.OriginalDate == "") {
		return Suggested{}, ErrCandidate
	}
	if strings.TrimSpace(intent.Category) == "" || !intent.Update && (target != "" || intent.OriginalDate != "") || intent.Update && !intent.Confirm && intent.Date == "" && intent.Yen == nil && intent.NextMonthDay == nil {
		return Suggested{}, ErrCandidate
	}
	for _, d := range []string{intent.OriginalDate, intent.Date} {
		if d != "" {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				return Suggested{}, ErrCandidate
			}
		}
	}
	answer := Suggested{Version: s.Version}
	var f Fact
	if intent.Update {
		for _, row := range s.Facts {
			if intent.DebitOnly && (row.Yen == nil || *row.Yen >= 0) {
				continue
			}
			if intent.Confirm && row.Confidence != "estimated" {
				continue
			}
			if managedID(row.ID) || s.Evidence[row.ID].Included || s.linked[row.ID] != "" || strings.HasPrefix(row.ID, "csv/") && row.Confidence == "confirmed" {
				continue
			}
			if row.Category != intent.Category || intent.OriginalDate != "" && intent.OriginalDate != row.Date || target != "" && row.ID != target {
				continue
			}
			if intent.NextMonthDay != nil {
				if row.Date < s.since() || row.Date > s.End || row.Date == "" {
					continue
				}
				// 一部の月だけを除くと別の予定を一意の候補と誤認するため、元の日付を求める。
				date, err := FollowingMonth(row.Date, *intent.NextMonthDay)
				if err != nil {
					return Suggested{}, err
				}
				intent.Date = date
			}
			answer.Options = append(answer.Options, row)
		}
		if len(answer.Options) == 0 {
			return Suggested{}, ErrCandidate
		}
		if len(answer.Options) > 1 {
			return answer, nil
		}
		f = answer.Options[0]
		answer.Options = nil
		if intent.Yen != nil && f.Yen != nil && (*intent.Yen < 0) != (*f.Yen < 0) {
			return Suggested{}, ErrCandidate
		}
	} else {
		key, err := identifier()
		if err != nil {
			return Suggested{}, err
		}
		f = Fact{ID: "manual/" + key, Category: intent.Category}
	}
	if intent.Date != "" {
		f.Date = intent.Date
	}
	if intent.Yen != nil {
		f.Yen = intent.Yen
	}
	f.Confidence = "estimated"
	if intent.Confirm {
		f.Confidence = "confirmed"
	}
	if f.Yen == nil || f.Date == "" {
		f.Confidence = "unknown"
	}
	if intent.Update && !intent.Confirm {
		for _, before := range s.Facts {
			if before.ID == f.ID && before.Date == f.Date && (before.Yen == f.Yen || before.Yen != nil && f.Yen != nil && *before.Yen == *f.Yen) {
				return Suggested{}, ErrCandidate
			}
		}
	}
	c := Candidate{Fact: f, Evidence: Evidence{Source: "本人の説明"}}
	if intent.NetIncome {
		if intent.Update != intent.Confirm || f.Yen == nil || *f.Yen <= 0 {
			return Suggested{}, ErrCandidate
		}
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
