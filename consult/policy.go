package consult

import (
	"strings"
	"unicode/utf8"
)

// Scope の空欄は既存の予算単位の編集。費目は予算IDから求める。
type PolicyChange struct {
	BudgetID, Text, Scope, Start, End string
	Pause                             bool
}

type PolicyWindow struct {
	Category, Start, End, Text string
	Pause                      bool
}

func (s Snapshot) policyAt(b Budget, day string) (string, string) {
	for _, w := range s.PolicyWindows {
		if w.Category == b.Category && w.Start <= day && day <= w.End {
			span := w.Start + "〜" + w.End
			if w.Pause {
				return "", span + "は方針を休止"
			}
			return w.Text, span
		}
	}
	if text := s.Policies[b.ID]; text != "" {
		return text, "この予算期間"
	}
	if text := s.DefaultPolicies[b.Category]; text != "" {
		return text, "全期間共通"
	}
	return "", ""
}

func (s *Snapshot) policy(c PolicyChange) (before, after string, count int, err error) {
	c.Text = strings.TrimSpace(c.Text)
	if utf8.RuneCountInString(c.Text) > 500 {
		return "", "", 0, ErrCandidate
	}
	for _, b := range s.Budgets {
		if b.ID != c.BudgetID {
			continue
		}
		if c.Scope == "window" {
			if _, _, e := dates(c.Start, c.End); e != nil || c.Start < s.Start || c.End > s.End || c.Start > b.End || c.End < b.Start || (c.Pause && c.Text != "") {
				return "", "", 0, ErrCandidate
			}
			next := PolicyWindow{b.Category, c.Start, c.End, c.Text, c.Pause}
			after = next.description()
			for i, w := range s.PolicyWindows {
				if w.Category != b.Category || w.End < c.Start || c.End < w.Start {
					continue
				}
				if w.Start != c.Start || w.End != c.End {
					return "", "", 0, ErrCandidate
				}
				if w == next {
					return after, after, 0, nil
				}
				if after == "" {
					s.PolicyWindows = append(s.PolicyWindows[:i], s.PolicyWindows[i+1:]...)
				} else {
					s.PolicyWindows[i] = next
				}
				return w.description(), after, 1, nil
			}
			if after == "" {
				return "", "", 0, nil
			}
			s.PolicyWindows = append(s.PolicyWindows, next)
			return "", after, 1, nil
		}
		if c.Start != "" || c.End != "" || c.Pause {
			return "", "", 0, ErrCandidate
		}
		notes, key := &s.Policies, b.ID
		switch c.Scope {
		case "default":
			notes, key = &s.DefaultPolicies, b.Category
		case "":
		default:
			return "", "", 0, ErrCandidate
		}
		before = (*notes)[key]
		if before == c.Text {
			return before, before, 0, nil
		}
		if *notes == nil {
			*notes = map[string]string{}
		}
		if c.Text == "" {
			delete(*notes, key)
		} else {
			(*notes)[key] = c.Text
		}
		return before, c.Text, 1, nil
	}
	return "", "", 0, ErrCandidate
}

func (w PolicyWindow) description() string {
	if w.Pause {
		return "方針を休止"
	}
	return w.Text
}
