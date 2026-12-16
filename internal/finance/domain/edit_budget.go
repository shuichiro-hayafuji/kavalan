package domain

// BudgetEdit は直前の案の金額だけを変更する。配分方法と支払日は元の行から引き継ぐ。
type BudgetEdit struct {
	Category string
	Start    string `json:",omitempty"`
	Yen      *int64
}

// EditDraft は直前の案を変更せず、指定した費目と期間にだけ新しい金額を割り当てる。
func EditDraft(rows []Difference, edits []BudgetEdit, keepFood bool) ([]NewBudgetRow, []int, error) {
	if len(rows) == 0 || len(edits) == 0 || len(edits) > len(rows) {
		return nil, nil, ErrChange
	}
	byIndex := map[int]*int64{}
	for _, change := range edits {
		if change.Yen == nil || change.Category == "" || (change.Category == "食費" && keepFood) {
			return nil, nil, ErrChange
		}
		index := -1
		for i, d := range rows {
			if d.Category == change.Category && (change.Start == "" || change.Start == d.Start) {
				if index >= 0 {
					return nil, nil, ErrChange
				}
				index = i
			}
		}
		if index < 0 || byIndex[index] != nil {
			return nil, nil, ErrChange
		}
		byIndex[index] = change.Yen
	}

	var changed []int
	next := make([]NewBudgetRow, len(rows))
	for i, d := range rows {
		if d.New == nil || d.New.Yen == nil || d.New.Category != d.Category || d.New.Start != d.Start {
			return nil, nil, ErrChange
		}
		next[i] = *d.New
		value := *d.New.Yen
		if n := byIndex[i]; n != nil {
			if *n < 0 || *n > 999999999 {
				return nil, nil, ErrChange
			}
			changed = append(changed, i)
			value = *n
		}
		next[i].Yen = &value
	}
	return next, changed, nil
}
