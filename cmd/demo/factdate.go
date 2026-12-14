package main

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var errSpecifyYear = errors.New("予測期間内で日付を一つに絞れません。西暦を含めて入力してください。")
var errInvalidDate = errors.New("存在しない日付です。年月日を確認してください。")

// 年を明記した日付は期間外でも維持する。月日だけなら基準日以降の期間内で一意な年を使う。
func factDate(raw string, window consult.ForecastWindow) (string, error) {
	if raw == "" {
		return "", nil
	}
	parts := dateParts.FindStringSubmatch(narrow(raw))
	if parts == nil {
		return "", consult.ErrCandidate
	}
	month, _ := strconv.Atoi(parts[2])
	day, _ := strconv.Atoi(parts[3])
	suffix := fmt.Sprintf("-%02d-%02d", month, day)
	if _, err := time.Parse(time.DateOnly, "2000"+suffix); err != nil {
		return "", errInvalidDate
	}
	if parts[1] != "" {
		date := parts[1] + suffix
		if _, err := time.Parse(time.DateOnly, date); err != nil || parts[1] == "0000" {
			return "", errInvalidDate
		}
		return date, nil
	}
	start, e1 := time.Parse(time.DateOnly, window.Start)
	end, e2 := time.Parse(time.DateOnly, window.End)
	if e1 != nil || e2 != nil || end.Before(start) || end.After(start.AddDate(1, 0, 0)) {
		return "", errSpecifyYear
	}
	var resolved string
	for year := start.Year(); year <= end.Year(); year++ {
		date := fmt.Sprintf("%04d", year) + suffix
		if _, err := time.Parse(time.DateOnly, date); err != nil || date < window.Start || date > window.End {
			continue
		}
		if resolved != "" {
			return "", errSpecifyYear
		}
		resolved = date
	}
	if resolved == "" {
		return "", errSpecifyYear
	}
	return resolved, nil
}

// 相談の照会範囲は予測期間内に限る。期間外の予定も記録できる入力支援とはここが異なる。
func consultationDate(t consult.Turn, raw string) string {
	date, err := factDate(raw, consult.ForecastWindow{Start: t.Start, End: t.End})
	if err != nil || date < t.Start || date > t.End {
		return ""
	}
	return date
}
