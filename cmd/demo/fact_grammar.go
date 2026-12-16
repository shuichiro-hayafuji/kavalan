package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/httpapi"
)

type extractFunc = httpapi.Extract

const dateToken = input.DateToken

var (
	calendar       = input.Calendar
	dateParts      = input.DateParts
	exactDate      = input.ExactDate
	relativeYear   = input.RelativeYear
	errSpecifyYear = input.ErrSpecifyYear
)

func narrow(v string) string            { return input.Narrow(v) }
func readDate(v string) (string, error) { return input.ReadDate(v) }

// 相談の照会範囲は予測期間内に限る。期間外の予定も記録できる入力支援とはここが異なる。
func consultationDate(t consult.Turn, raw string) string {
	date, err := input.FactDate(raw, consult.ForecastWindow{Start: t.Start, End: t.End})
	if err != nil || date < t.Start || date > t.End {
		return ""
	}
	return date
}
