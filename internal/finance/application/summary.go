package application

import "github.com/shuichiro-hayafuji/kavalan/forecast"

// PeriodClosings は画面用の日別残高を残し、相談用には各期末の行だけを取り出す。
func PeriodClosings(report forecast.Report) []forecast.Day {
	var ends []forecast.Day
	for _, d := range report.Days {
		if len(ends) < len(report.Periods) && d.Date == report.Periods[len(ends)].End {
			ends = append(ends, d)
		}
	}
	return ends
}
