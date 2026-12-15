package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// 同日の単発入金はそのまま残す。重複なら継続予定の該当月だけを休止する。
type IncomeOverlap struct {
	Token, Category, Date, Month string
	Yen                          int64
	Existing                     []IncomeEntry
	CanSkip                      bool
	Choice                       string
}
type IncomeEntry struct {
	Yen                         int64
	Confirmed, Included, Linked bool
}

func (s Snapshot) checkIncome(in ScheduleInput, merged *ScheduleData, old Schedule, review *ScheduleReview) (bool, error) {
	if len(in.Rules) == 0 && len(in.IncomeChoices) == 0 {
		return false, nil
	}
	type key struct{ date, category string }
	manual := map[key][]IncomeEntry{}
	for _, f := range s.Facts {
		if managedID(f.ID) || !plannedIncome(f) {
			continue
		}
		k := key{f.Date, strings.TrimSpace(f.Category)}
		manual[k] = append(manual[k], IncomeEntry{*f.Yen, f.Confidence == "confirmed", s.Evidence[f.ID].Included, s.linked[f.ID] != ""})
	}
	prior := map[string]Occurrence{}
	for _, line := range old.Lines {
		prior[line.Key] = line.Occurrence
	}
	pending, changed := false, false
	total, used := 0, 0
	for _, line := range review.Schedule.Lines {
		if line.Card != "" || line.Yen <= 0 || prior[line.Key] == line.Occurrence {
			continue
		}
		rows := manual[key{line.Payment, strings.TrimSpace(line.Category)}]
		if len(rows) == 0 {
			continue
		}
		total += len(rows)
		if total > 1000 {
			return false, ErrLimit
		}
		ruleID := line.Key[:len(line.Key)-8]
		id := "series/" + line.Key
		item := IncomeOverlap{Category: line.Category, Date: line.Payment, Month: line.Use[:7], Yen: line.Yen, Existing: rows, CanSkip: in.Single == nil && s.linked[id] == "" && !s.Evidence[id].Included}
		data, err := json.Marshal([]any{s.Version, line.Key, item})
		if err != nil {
			return false, err
		}
		item.Token = fmt.Sprintf("%x", sha256.Sum256(data))
		if choice, ok := in.IncomeChoices[item.Token]; ok {
			used++
			item.Choice = choice
			switch choice {
			case "distinct":
			case "skip":
				if !item.CanSkip {
					return false, ErrSchedule
				}
				if !changed {
					*merged = merged.clone()
					changed = true
				}
				for i := range merged.Rules {
					r := &merged.Rules[i]
					if r.ID != ruleID {
						continue
					}
					if r.Exceptions == nil {
						r.Exceptions = map[string]Adjustment{}
					}
					r.Exceptions[item.Month] = Adjustment{Skip: true}
					break
				}
			default:
				return false, ErrSchedule
			}
		} else {
			pending = true
		}
		review.IncomeOverlaps = append(review.IncomeOverlaps, item)
	}
	if used != len(in.IncomeChoices) {
		return false, ErrSchedule
	}
	if pending {
		review.After = review.Before
		return true, nil
	}
	if changed {
		plan, err := s.scheduleFor(*merged)
		if err != nil {
			return false, err
		}
		review.Schedule = plan
	}
	return false, nil
}

// 単発を後から入力する場合も、同日・同費目の継続入金は金額差を示して確認する。
type RecurringIncomeMatch struct {
	Yen, Delta       int64
	Included, Linked bool
}

func sameIncomeDay(input, saved Fact) bool {
	return strings.HasPrefix(saved.ID, "series/") && !managedID(input.ID) && plannedIncome(input) && plannedIncome(saved) &&
		input.Date == saved.Date && strings.TrimSpace(input.Category) == strings.TrimSpace(saved.Category)
}

func (r *RowReview) checkIncomeChoice(version string) error {
	if len(r.RecurringIncome) == 0 {
		if r.Candidate.IncomeToken != "" {
			r.Candidate.Distinct = false
		}
		r.Candidate.IncomeToken = ""
		return nil
	}
	// 版・入力・照合先を変えた場合に以前の別取引確認を引き継がない。
	c := &r.Candidate
	data, err := json.Marshal([]any{version, c.Fact, c.Evidence.Included, r.Matches, r.RecurringIncome})
	if err != nil {
		return err
	}
	token := fmt.Sprintf("%x", sha256.Sum256(data))
	if token != c.IncomeToken {
		c.Distinct = false
	}
	c.IncomeToken = token
	return nil
}
