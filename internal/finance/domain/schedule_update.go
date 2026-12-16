package domain

import "slices"

type ScheduleItems struct {
	Rules []Series
	Bills []Bill
}

func (b Bill) SameBreakdown(other Bill) bool {
	if len(b.Included) != len(other.Included) {
		return false
	}
	for id, value := range b.Included {
		if got, ok := other.Included[id]; !ok || got != value {
			return false
		}
	}
	return true
}

// Merge は対象のルールとカード・引落月だけを差し替える。
// 展開時の検査に渡すため、既存の順番を保ち、追加分は入力順で末尾に置く。
func (s ScheduleItems) Merge(update ScheduleItems) (ScheduleItems, error) {
	if len(update.Rules)+len(update.Bills) > 1000 {
		return ScheduleItems{}, ErrSchedule
	}
	out := ScheduleItems{Rules: slices.Clone(s.Rules), Bills: slices.Clone(s.Bills)}
	// 添字が負の項目は今回の入力に既に現れた。
	rules := make(map[string]int, len(s.Rules))
	for i, rule := range s.Rules {
		rules[rule.ID] = i
	}
	for _, rule := range update.Rules {
		i, exists := rules[rule.ID]
		if !exists {
			out.Rules = append(out.Rules, rule)
		} else if i < 0 {
			return ScheduleItems{}, ErrSchedule
		} else {
			out.Rules[i] = rule
		}
		rules[rule.ID] = -1
	}
	bills := make(map[string]int, len(s.Bills))
	for i, b := range s.Bills {
		if b.Key() == "" {
			return ScheduleItems{}, ErrSchedule
		}
		bills[b.Key()] = i
	}
	for _, b := range update.Bills {
		key := b.Key()
		i, exists := bills[key]
		if key == "" || exists && i < 0 {
			return ScheduleItems{}, ErrSchedule
		}
		if !exists {
			out.Bills = append(out.Bills, b)
		} else {
			// 内訳なしと空の内訳を往復しても履歴を進めない。
			if b.SameBreakdown(s.Bills[i]) {
				b.Included = s.Bills[i].Included
			}
			out.Bills[i] = b
		}
		bills[key] = -1
	}
	if len(out.Rules)+len(out.Bills) > 1000 {
		return ScheduleItems{}, ErrSchedule
	}
	return out, nil
}
