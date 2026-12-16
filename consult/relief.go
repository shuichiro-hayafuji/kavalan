package consult

import "sort"

// ReliefWindow はカード払いで累計の必要手取りが少なくなる連続期間。
// Ends は差がなくなる最初の日。期間内に差がなくならないときは空欄。
type ReliefWindow struct {
	Start, Ends   string
	Initial, Peak int64
	PeakDate      string
}

func reliefWindows(before, after FundingPlan) []ReliefWindow {
	// 同じ日の変化をまとめ、期限が片方にしかない日にも累計の差を引き継ぐ。
	change := make(map[string]int64)
	for _, d := range before.Deadlines {
		change[d.Date] += d.Additional
	}
	for _, d := range after.Deadlines {
		change[d.Date] -= d.Additional
	}
	var dates []string
	for date := range change {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	var windows []ReliefWindow
	var gap int64
	for _, date := range dates {
		next := gap + change[date]
		switch {
		case gap <= 0 && next > 0:
			windows = append(windows, ReliefWindow{Start: date, Initial: next, Peak: next, PeakDate: date})
		case gap > 0 && next <= 0:
			windows[len(windows)-1].Ends = date
		case gap > 0 && next > windows[len(windows)-1].Peak:
			w := &windows[len(windows)-1]
			w.Peak, w.PeakDate = next, date
		}
		gap = next
	}
	return windows
}
