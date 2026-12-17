package domain

// RoomUnknown は未確認の内訳。日付未定は他の区分と重なる。
type RoomUnknown struct {
	Income, Debit, MissingAmount, Zero, Undated int
}

func (w Window) Unknown(e Entry) bool {
	return e.Confidence == "unknown" && !e.Included && !e.Linked &&
		(e.Date == "" || e.Date >= w.Start && e.Date <= w.End)
}

func (w Window) UnknownBy(f Entry, end string) bool {
	return f.Date <= end && w.Unknown(f)
}

func (w Window) UnknownThrough(entries []Entry, end string) (count int, unknown RoomUnknown) {
	for _, f := range entries {
		if !w.UnknownBy(f, end) {
			continue
		}
		count++
		if f.Date == "" {
			unknown.Undated++
		}
		switch {
		case f.Yen == nil:
			unknown.MissingAmount++
		case *f.Yen > 0:
			unknown.Income++
		case *f.Yen < 0:
			unknown.Debit++
		default:
			unknown.Zero++
		}
	}
	return count, unknown
}
