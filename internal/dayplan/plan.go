// Package dayplan は本人が示した1日分の空き時間だけを使って予定を組む。
package dayplan

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrPlan = errors.New("日付、空き時間、活動と固定条件を確認してください")

type Priority string

const (
	High   Priority = "high"
	Medium Priority = "medium"
	Low    Priority = "low"
)

// Slot は対象日の午前0時からの分数。終了時刻は含めない。
type Slot struct{ Start, End int }

func (s Slot) valid() bool          { return s.Start >= 0 && s.Start < s.End && s.End <= 1440 }
func (s Slot) overlaps(v Slot) bool { return s.Start < v.End && v.Start < s.End }

type Activity struct {
	ID, Title, Due string
	Priority       Priority
	Minutes        int
	Fixed          *Slot
	// 補助候補は明示的に選んだときだけ参加する。
	Optional bool
}
type Day struct {
	Date       string
	Free       []Slot
	Activities []Activity
}
type Placement struct {
	ID string
	Slot
}
type Decision struct {
	Activity
	Estimated bool
	When      *Slot
	Reason    string
}
type Plan struct {
	Decisions   []Decision
	Suggestions []Activity
}

func dateOK(d string) bool {
	t, e := time.Parse(time.DateOnly, d)
	return e == nil && t.Year() > 0
}
func available(free, busy []Slot, s Slot) bool {
	if !s.valid() {
		return false
	}
	for _, v := range busy {
		if s.overlaps(v) {
			return false
		}
	}
	for _, v := range free {
		if s.Start >= v.Start && s.End <= v.End {
			return true
		}
	}
	return false
}

func (d Day) candidates(selected []string, h History) (Plan, []Slot, error) {
	var p Plan
	var busy []Slot
	if !dateOK(d.Date) || len(d.Free) == 0 || len(d.Activities) == 0 || len(d.Activities) > 100 {
		return p, nil, ErrPlan
	}
	for i, v := range d.Free {
		if !v.valid() || i > 0 && d.Free[i-1].End > v.Start {
			return p, nil, ErrPlan
		}
	}
	choices := map[string]bool{}
	for _, id := range selected {
		if choices[id] {
			return Plan{}, nil, ErrPlan
		}
		choices[id] = true
	}
	seen := map[string]bool{}
	for _, a := range d.Activities {
		if strings.TrimSpace(a.ID) == "" || seen[a.ID] || strings.TrimSpace(a.Title) == "" || a.Due != "" && !dateOK(a.Due) || a.Minutes < 0 || a.Minutes > 1440 {
			return Plan{}, nil, ErrPlan
		}
		seen[a.ID] = true
		v := Decision{Activity: a}
		switch a.Priority {
		case High:
			if a.Optional || a.Fixed == nil || !available(d.Free, busy, *a.Fixed) {
				return Plan{}, nil, ErrPlan
			}
			s := *a.Fixed
			v.Fixed = &s
			v.When = &s
			v.Minutes = s.End - s.Start
			v.Reason = "本人が指定した最上位の時間を固定"
			busy = append(busy, s)
		case Medium, Low:
			if a.Fixed != nil {
				return Plan{}, nil, ErrPlan
			}
			if a.Optional {
				if !choices[a.ID] {
					p.Suggestions = append(p.Suggestions, a)
					continue
				}
				delete(choices, a.ID)
			}
			if a.Minutes == 0 {
				v.Minutes = 30
				v.Estimated = true
			}
			v.Reason = reason(v, h)
		default:
			return Plan{}, nil, ErrPlan
		}
		p.Decisions = append(p.Decisions, v)
	}
	if len(choices) > 0 {
		return Plan{}, nil, ErrPlan
	}
	return p, busy, nil
}

func reason(v Decision, h History) string {
	r := "優先度は中"
	if v.Priority == Low {
		r = "優先度は低"
	}
	if v.Due != "" {
		r += "、期限は" + v.Due
	}
	if n := h[v.ID]; n.Deferred+n.Missed > 0 {
		r += fmt.Sprintf("、見送り%d回、未実施の申告%d回", n.Deferred, n.Missed)
	}
	if v.Estimated {
		r += "、所要時間は30分と仮定"
	}
	return r
}

func (d Day) Propose(selected []string, h History) (Plan, error) {
	p, busy, err := d.candidates(selected, h)
	if err != nil {
		return Plan{}, err
	}
	sort.SliceStable(p.Decisions, func(i, j int) bool {
		a, b := p.Decisions[i], p.Decisions[j]
		if a.Priority != b.Priority {
			return a.Priority == High || b.Priority == Low
		}
		if a.Due != b.Due {
			return a.Due != "" && (b.Due == "" || a.Due < b.Due)
		}
		x, y := h[a.ID], h[b.ID]
		return x.Deferred+x.Missed > y.Deferred+y.Missed
	})
	for i := range p.Decisions {
		v := &p.Decisions[i]
		if v.Priority == High {
			continue
		}
		for _, window := range d.Free {
			start := window.Start
			for start+v.Minutes <= window.End {
				s := Slot{start, start + v.Minutes}
				next := start
				for _, w := range busy {
					if s.overlaps(w) && w.End > next {
						next = w.End
					}
				}
				if next == start {
					v.When = &s
					busy = append(busy, s)
					break
				}
				start = next
			}
			if v.When != nil {
				break
			}
		}
		if v.When == nil {
			v.Reason += "。順番が来た時点で連続した空き時間が不足"
		} else {
			v.Reason += "。空き時間に収まるため採用"
		}
	}
	p.chronological()
	return p, nil
}

func (p Plan) chronological() {
	sort.SliceStable(p.Decisions, func(i, j int) bool {
		a, b := p.Decisions[i].When, p.Decisions[j].When
		return a != nil && (b == nil || a.Start < b.Start)
	})
}

// Revise は中・低の配置をまとめて置き換える。最上位は元の条件から復元する。
func (d Day) Revise(selected []string, placements []Placement, h History) (Plan, error) {
	p, busy, err := d.candidates(selected, h)
	if err != nil {
		return Plan{}, err
	}
	slots := map[string]Slot{}
	for _, v := range placements {
		if _, ok := slots[v.ID]; ok || !available(d.Free, busy, v.Slot) {
			return Plan{}, ErrPlan
		}
		slots[v.ID] = v.Slot
		busy = append(busy, v.Slot)
	}
	for i := range p.Decisions {
		v := &p.Decisions[i]
		if v.Priority == High {
			continue
		}
		if s, ok := slots[v.ID]; ok {
			delete(slots, v.ID)
			v.When = &s
			v.Minutes = s.End - s.Start
			v.Estimated = false
			v.Reason = reason(*v, h) + "。指定した時間に変更"
		} else {
			v.Reason += "。今回の案から除外"
		}
	}
	if len(slots) > 0 {
		return Plan{}, ErrPlan
	}
	p.chronological()
	return p, nil
}

type Count struct{ Deferred, Missed int }
type History map[string]Count

// Outcome は確定時の候補一覧と本人が未実施を申告した活動だけを記録する。
type Outcome struct {
	Included, Deferred, Missed []string
}

func (p Plan) Outcome() Outcome {
	var o Outcome
	for _, v := range p.Decisions {
		if v.When == nil {
			o.Deferred = append(o.Deferred, v.ID)
		} else {
			o.Included = append(o.Included, v.ID)
		}
	}
	return o
}

// Summarize は確定キーごとに1件の履歴から毎回再計算する。通信状態は参照しない。
func Summarize(records map[string]Outcome) (History, error) {
	h := History{}
	for key, r := range records {
		if key == "" {
			return nil, ErrPlan
		}
		seen := map[string]bool{}
		for _, id := range r.Included {
			if id == "" || seen[id] {
				return nil, ErrPlan
			}
			seen[id] = true
		}
		for _, id := range r.Deferred {
			if _, ok := seen[id]; ok || id == "" {
				return nil, ErrPlan
			}
			seen[id] = false
			n := h[id]
			n.Deferred++
			h[id] = n
		}
		for _, id := range r.Missed {
			if !seen[id] {
				return nil, ErrPlan
			}
			seen[id] = false
			n := h[id]
			n.Missed++
			h[id] = n
		}
	}
	return h, nil
}
