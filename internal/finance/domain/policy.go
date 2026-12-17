package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrPolicy = errors.New("方針の指定が不正です")

type Policies struct {
	Windows         []PolicyWindow
	Period, Default map[string]string
}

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

func (s Policies) Effective(b Budget, day string) (PolicySpan, string) {
	result := PolicySpan{Start: day, End: day}
	for _, w := range s.Windows {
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
	if text := s.Period[b.ID]; text != "" {
		result.Text = text
		return result, "この予算期間"
	}
	if text := s.Default[b.Category]; text != "" {
		result.Text = text
		return result, "全期間共通"
	}
	return result, ""
}

func (s *Policies) Edit(c PolicyChange, b Budget, start, end string) (before, after string, count int, err error) {
	c.Text = strings.TrimSpace(c.Text)
	if utf8.RuneCountInString(c.Text) > 500 {
		return "", "", 0, ErrPolicy
	}
	if b.ID == "" || b.ID != c.BudgetID {
		return "", "", 0, ErrPolicy
	}
	if c.Scope == "window" {
		if _, _, e := Dates(c.Start, c.End); e != nil || c.Start < start || c.End > end || c.Start > b.End || c.End < b.Start || (c.Pause && c.Text != "") {
			return "", "", 0, ErrPolicy
		}
		next := PolicyWindow{b.Category, c.Start, c.End, c.Text, c.Pause}
		after = next.description()
		for i, w := range s.Windows {
			if w.Category != b.Category || w.End < c.Start || c.End < w.Start {
				continue
			}
			if w.Start != c.Start || w.End != c.End {
				return "", "", 0, ErrPolicy
			}
			if w == next {
				return after, after, 0, nil
			}
			if after == "" {
				s.Windows = append(s.Windows[:i], s.Windows[i+1:]...)
			} else {
				s.Windows[i] = next
			}
			return w.description(), after, 1, nil
		}
		if after == "" {
			return "", "", 0, nil
		}
		s.Windows = append(s.Windows, next)
		return "", after, 1, nil
	}
	if c.Start != "" || c.End != "" || c.Pause {
		return "", "", 0, ErrPolicy
	}
	notes, key := &s.Period, b.ID
	switch c.Scope {
	case "default":
		notes, key = &s.Default, b.Category
	case "":
	default:
		return "", "", 0, ErrPolicy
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

func (w PolicyWindow) description() string {
	if w.Pause {
		return "方針を休止"
	}
	return w.Text
}

// PeriodAt は検索日を含む予算が一つのときに、その予算と見通しが重なる期間を返す。
// 文面が同じでも、休止期間と方針を指定していない期間は分ける。
func (s Policies) PeriodAt(w Window, budgets []Budget, category, day string) (*Budget, []PolicySpan, error) {
	if _, _, err := Dates(day, day); err != nil || day < w.Start || day > w.End || strings.TrimSpace(category) == "" {
		return nil, nil, ErrPolicy
	}
	var found *Budget
	for _, b := range budgets {
		if b.Category != category || day < b.Start || day > b.End {
			continue
		}
		if found != nil {
			return nil, nil, ErrPolicy
		}
		found = &b
	}
	if found == nil {
		return nil, nil, nil
	}
	start, end, e := Dates(max(w.Start, found.Start), min(w.End, found.End))
	if e != nil {
		return nil, nil, ErrPolicy
	}
	var spans []PolicySpan
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		span, _ := s.Effective(*found, d.Format(time.DateOnly))
		if n := len(spans); n > 0 {
			last := &spans[n-1]
			if span.Text == last.Text && span.Pause == last.Pause {
				last.End = span.End
				continue
			}
		}
		spans = append(spans, span)
	}
	return found, spans, nil
}
