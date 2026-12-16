package dayplan

import "errors"

var ErrChoicesChanged = errors.New("翌週の判断が更新されました")

// Record は採否を履歴に残す。次回の方針に使うのは本人が明示した条件だけ。
func (v *Choices) Record(revision int, c WeekChoice) error {
	if !c.Valid() {
		return ErrPlan
	}
	if v.Revision != revision {
		return ErrChoicesChanged
	}
	// 呼び出し側が提案や方針を編集しても、当時の記録は変えない。
	if c.Advice.Remaining != nil {
		remaining := *c.Advice.Remaining
		c.Advice.Remaining = &remaining
	}
	if c.Advice.Rule != nil {
		rule := *c.Advice.Rule
		c.Advice.Rule = &rule
	}
	if c.Shared != nil {
		rule := *c.Shared
		c.Shared = &rule
		if v.Rules == nil {
			v.Rules = map[string]WeekRule{}
		}
		v.Rules[c.Advice.Input.Title] = rule
	}
	v.Records = append(v.Records, c)
	v.Revision++
	return nil
}

// ReviseRule は保存済みの方針だけを訂正する。nil は解除を表す。
func (v *Choices) ReviseRule(revision int, title string, rule *WeekRule) error {
	if v.Revision != revision {
		return ErrChoicesChanged
	}
	if _, ok := v.Rules[title]; !ok {
		return ErrPlan
	}
	if rule == nil {
		delete(v.Rules, title)
	} else if rule.Valid() {
		v.Rules[title] = *rule
	} else {
		return ErrPlan
	}
	v.Revision++
	return nil
}

// WeekSelection は端末が開いた時点の判断とその対象週を表す。
type WeekSelection struct {
	Start    string
	Revision int
}

// Check は指定した週で最後に本人が採用した活動だけを日別試算へ渡す。
func (s WeekSelection) Check(c Choices, d Day, costs []Cost) error {
	if c.Revision != s.Revision || len(d.Activities) != 1 || !dateOK(d.Date) {
		return ErrChoicesChanged
	}
	a := d.Activities[0]
	for i := len(c.Records) - 1; i >= 0; i-- {
		record := c.Records[i]
		v := record.Advice.Input
		if v.Start != s.Start || v.Title != a.Title {
			continue
		}
		if record.Count <= 0 || record.Action == "skip" || d.Date < v.Start || d.Date > record.Advice.End || a.Minutes != v.Minutes || a.Priority != Medium || a.Fixed != nil || a.Due != "" || a.Optional {
			return ErrChoicesChanged
		}
		if costs != nil && (len(costs) != 1 || costs[0].Yen == nil || *costs[0].Yen != v.Cost || costs[0].Category != v.Category) {
			return ErrChoicesChanged
		}
		return nil
	}
	return ErrChoicesChanged
}
