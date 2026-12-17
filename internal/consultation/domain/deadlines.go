package domain

import (
	"slices"
	"time"
)

// Deadlines は同じ相談で照会した期限だけを選択肢にする。金額や入出金の内容は持たない。
type Deadlines struct {
	Ends               []string
	Selected           string
	Choosing, Expenses bool
}

func (d *Deadlines) Record(end string) {
	if end != "" && !slices.Contains(d.Ends, end) {
		d.Ends = append(d.Ends, end)
	}
}

// Choose は選択待ちの間も直前の選択日を残す。候補外の日は新しい期限として追加しない。
func (d *Deadlines) Choose(end string) bool {
	if !slices.Contains(d.Ends, end) {
		d.Choosing = true
		return false
	}
	d.Choosing, d.Expenses, d.Selected = false, false, end
	return true
}

// Resolve は内訳を再照会するたびに複数候補を示す。未確認支出の試算では選択済みの期限を使う。
func (d *Deadlines) Resolve(expenses bool) bool {
	if expenses && d.Selected != "" {
		return d.Choose(d.Selected)
	}
	if len(d.Ends) == 1 {
		return d.Choose(d.Ends[0])
	}
	d.Choosing, d.Expenses = true, expenses
	return false
}

// Valid は保存した候補と選択状態を現在の見通しの範囲で検証する。
func (d Deadlines) Valid(start, end string) bool {
	if len(d.Ends) == 0 || len(d.Ends) > MaxSteps || d.Expenses && !d.Choosing || d.Selected != "" && !slices.Contains(d.Ends, d.Selected) {
		return false
	}
	for i, v := range d.Ends {
		if _, err := time.Parse(time.DateOnly, v); err != nil || v < start || v > end || slices.Contains(d.Ends[:i], v) {
			return false
		}
	}
	return true
}
