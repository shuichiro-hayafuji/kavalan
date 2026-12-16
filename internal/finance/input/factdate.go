package input

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

var ErrSpecifyYear = errors.New("予測期間内で日付を一つに絞れません。西暦を含めて入力してください。")
var ErrInvalidDate = errors.New("存在しない日付です。年月日を確認してください。")

// 年を明記した日付は期間外でも維持する。月日だけなら基準日以降の期間内で一意な年を使う。
func FactDate(raw string, window application.ForecastWindow) (string, error) {
	if raw == "" {
		return "", nil
	}
	parts := DateParts.FindStringSubmatch(Narrow(raw))
	if parts == nil {
		return "", application.ErrCandidate
	}
	month, _ := strconv.Atoi(parts[2])
	day, _ := strconv.Atoi(parts[3])
	suffix := fmt.Sprintf("-%02d-%02d", month, day)
	if _, err := time.Parse(time.DateOnly, "2000"+suffix); err != nil {
		return "", ErrInvalidDate
	}
	if parts[1] != "" {
		date := parts[1] + suffix
		if _, err := time.Parse(time.DateOnly, date); err != nil || parts[1] == "0000" {
			return "", ErrInvalidDate
		}
		return date, nil
	}
	start, e1 := time.Parse(time.DateOnly, window.Start)
	end, e2 := time.Parse(time.DateOnly, window.End)
	if e1 != nil || e2 != nil || end.Before(start) || end.After(start.AddDate(1, 0, 0)) {
		return "", ErrSpecifyYear
	}
	var resolved string
	for year := start.Year(); year <= end.Year(); year++ {
		date := fmt.Sprintf("%04d", year) + suffix
		if _, err := time.Parse(time.DateOnly, date); err != nil || date < window.Start || date > window.End {
			continue
		}
		if resolved != "" {
			return "", ErrSpecifyYear
		}
		resolved = date
	}
	if resolved == "" {
		return "", ErrSpecifyYear
	}
	return resolved, nil
}
