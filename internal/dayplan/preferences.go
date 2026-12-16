package dayplan

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const Pause Priority = "pause"

var ErrPaused = errors.New("全活動が休止期間に含まれます")

// Preference は本人が保存した順に並べる。終了日を含み、空欄なら無期限。
type Preference struct {
	Title, Start, End string
	Mode              Priority
}
type Preferences struct {
	Revision int
	Rules    []Preference
}

func (p Preferences) Valid() bool {
	if p.Revision < 0 || len(p.Rules) > 100 {
		return false
	}
	seen := map[Preference]bool{}
	for _, r := range p.Rules {
		if seen[r] || r.Title == "" || strings.TrimSpace(r.Title) != r.Title || strings.ContainsAny(r.Title, "\r\n\x00") || utf8.RuneCountInString(r.Title) > 200 || !dateOK(r.Start) || r.End != "" && (!dateOK(r.End) || r.End < r.Start) || r.Mode != Medium && r.Mode != Low && r.Mode != Pause {
			return false
		}
		seen[r] = true
	}
	return true
}

// on は指定日に有効な方針を活動名ごとに返す。重なる期間は最後の指定を使う。
func (p Preferences) on(date string) map[string]Preference {
	current := map[string]Preference{}
	for _, r := range p.Rules {
		if r.Start <= date && (r.End == "" || date <= r.End) {
			current[r.Title] = r
		}
	}
	return current
}

// Apply は当日候補だけを対象にする。固定予定と元の入力は書き換えない。
func (p Preferences) Apply(d Day) (Day, []Preference, error) {
	if !p.Valid() {
		return Day{}, nil, ErrPlan
	}
	if _, _, err := d.candidates(nil, nil); err != nil {
		return Day{}, nil, err
	}
	current := p.on(d.Date)
	filtered := d
	filtered.Activities = nil
	var applied []Preference
	for _, a := range d.Activities {
		if r, ok := current[a.Title]; ok && a.Priority != High {
			applied = append(applied, r)
			if r.Mode == Pause {
				continue
			}
			a.Priority = r.Mode
		}
		filtered.Activities = append(filtered.Activities, a)
	}
	if len(filtered.Activities) == 0 {
		return Day{}, applied, ErrPaused
	}
	return filtered, applied, nil
}
