package domain

import (
	"sort"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type IncomeDelay struct {
	FactID, Date string
	Exclude      bool
}
type DelayedIncome struct {
	IncomeDelay
	Category, Original string
}

func (w Window) EstimatedIncome(entries []Entry, start, end, category string) []Fact {
	var out []Fact
	for _, f := range entries {
		if f.Confidence == "estimated" && f.Yen != nil && *f.Yen > 0 && f.Date >= start && f.Date >= w.Start && f.Date <= end && !f.Linked && !f.Included && (category == "" || f.Category == category) {
			out = append(out, f.Fact)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// 呼び出しごとに作った試算用のイベントだけを変更する。
func OmitEstimatedIncome(base []forecast.Event, estimates []Fact) int {
	skip := map[string]bool{}
	for _, f := range estimates {
		skip["fact/"+f.ID] = true
	}
	n := 0
	for i, event := range base {
		if skip[event.ID] {
			base[i].Yen = nil
			n++
		}
	}
	return n
}

// ApplyIncomeTiming はすべての指定を照合してから試算用の予定だけを変更する。
func (w Window) ApplyIncomeTiming(base []forecast.Event, entries []Entry, all bool, changes []IncomeDelay) ([]DelayedIncome, int, error) {
	if all && len(changes) > 0 {
		return nil, 0, ErrChange
	}
	estimates := w.EstimatedIncome(entries, w.Start, w.End, "")
	if all {
		return nil, OmitEstimatedIncome(base, estimates), nil
	}
	candidates := map[string]Fact{}
	for _, f := range estimates {
		candidates[f.ID] = f
	}
	indices := map[string]int{}
	for i, e := range base {
		indices[e.ID] = i
	}
	var delays []DelayedIncome
	for _, delay := range changes {
		f, ok := candidates[delay.FactID]
		_, inBase := indices["fact/"+delay.FactID]
		if !ok || !inBase {
			return nil, 0, ErrChange
		}
		delete(candidates, delay.FactID)
		if delay.Exclude {
			if delay.Date != "" {
				return nil, 0, ErrChange
			}
		} else if _, err := time.Parse(time.DateOnly, delay.Date); err != nil || delay.Date <= f.Date || delay.Date > w.End {
			return nil, 0, ErrChange
		}
		delays = append(delays, DelayedIncome{delay, f.Category, f.Date})
	}
	for _, d := range delays {
		i := indices["fact/"+d.FactID]
		if d.Exclude {
			base[i].Yen = nil
		} else {
			base[i].Date = d.Date
		}
	}
	return delays, 0, nil
}
