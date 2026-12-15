package consult

import (
	"strings"
	"time"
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

type PolicySpan struct {
	Start, End string
	Text       string `json:",omitempty"`
	Pause      bool
}

func (s Snapshot) policyAt(b Budget, day string) (string, string) {
	span, scope := s.effectivePolicy(b, day)
	return span.Text, scope
}

func (s Snapshot) effectivePolicy(b Budget, day string) (PolicySpan, string) {
	result := PolicySpan{Start: day, End: day}
	for _, w := range s.PolicyWindows {
		if w.Category == b.Category && w.Start <= day && day <= w.End {
			span := w.Start + "〜" + w.End
			if w.Pause {
				result.Pause = true
				return result, span + "は方針を休止"
			}
			result.Text = w.Text
			return result, span
		}
	}
	if text := s.Policies[b.ID]; text != "" {
		result.Text = text
		return result, "この予算期間"
	}
	if text := s.DefaultPolicies[b.Category]; text != "" {
		result.Text = text
		return result, "全期間共通"
	}
	return result, ""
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

// policyPeriod は検索日に該当する一つの予算に限定し、基準日より前の方針は含めない。
func (s Snapshot) policyPeriod(q Query) (Selection, error) {
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	if q.Start != q.End || q.Start < s.since() || strings.TrimSpace(q.Category) == "" {
		return Selection{}, ErrCandidate
	}
	for _, b := range s.Budgets {
		if b.Category != q.Category || b.Start > q.Start || b.End < q.Start {
			continue
		}
		if len(r.Budgets) > 0 {
			return Selection{}, ErrCandidate
		}
		r.Budgets = []Budget{b}
		r.Remaining = map[string]int64{b.ID: b.Limit - b.Spent}
		r.Start = max(s.since(), b.Start)
		r.End = min(s.End, b.End)
		start, end, e := dates(r.Start, r.End)
		if e != nil {
			return Selection{}, ErrCandidate
		}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			span, _ := s.effectivePolicy(b, d.Format(time.DateOnly))
			if n := len(r.PolicySpans); n > 0 {
				last := &r.PolicySpans[n-1]
				if span.Text == last.Text && span.Pause == last.Pause {
					last.End = span.End
					continue
				}
			}
			r.PolicySpans = append(r.PolicySpans, span)
		}
	}
	return r, nil
}
