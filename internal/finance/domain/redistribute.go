package domain

// HoldDifference は変更対象と残額を求める。支払日の入力を待っている段階でも候補にできる。
func (b Budget) HoldDifference(start, end, mode, payment string, scheduled bool) (Difference, error) {
	if b.Start > end || b.End < start || b.Spent < 0 || b.Spent >= b.Limit {
		return Difference{}, ErrChange
	}
	h := &BudgetHold{Mode: mode, Payment: payment, Date: max(b.Start, start), Remaining: b.Limit - b.Spent}
	switch {
	case scheduled:
		if (b.Mode != "daily" && b.Mode != "dated") || mode == "" {
			return Difference{}, ErrChange
		}
		h.PreviousMode, h.PreviousPayment = b.Mode, b.Payment
	case mode == "":
		if b.Mode != "unknown" || b.Payment != "" {
			return Difference{}, ErrChange
		}
	default:
		if b.Mode != "hold" || b.Payment != "" || mode == "hold" {
			return Difference{}, ErrChange
		}
	}
	return Difference{ID: b.ID, Category: b.Category, Start: b.Start, End: b.End, Before: b.Limit, After: b.Limit, Hold: h}, nil
}

// ValidRedistribution は候補を実際の配分に使えるかを判定する。
func (d Difference) ValidRedistribution(end string) bool {
	h := d.Hold
	if h == nil {
		return false
	}
	if h.PreviousMode != "" && h.PreviousMode == h.Mode && h.Payment == h.PreviousPayment {
		return false
	}
	switch h.Mode {
	case "hold":
		return h.PreviousMode != "" && h.Payment == ""
	case "daily":
		return h.Payment == "" && d.End <= end
	case "unknown":
		return h.Payment == ""
	case "dated":
		_, _, e := Dates(h.Date, h.Payment)
		return e == nil && h.Payment <= end
	}
	return false
}
