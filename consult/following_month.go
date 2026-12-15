package consult

import (
	"errors"
	"time"
)

var ErrFollowingMonth = errors.New("翌月に該当する日がない予定があります。変更前の日付と変更先の日を指定してください。")

// FollowingMonth は予定日を基準にする。月末の超過を翌々月に繰り越さない。
func FollowingMonth(original string, day int) (string, error) {
	t, e := time.Parse(time.DateOnly, original)
	if e != nil {
		return "", ErrFollowingMonth
	}
	if day == 0 {
		day = t.Day()
	}
	first := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	if day < 1 || day > first.AddDate(0, 1, -1).Day() || first.Year() > 9999 {
		return "", ErrFollowingMonth
	}
	return first.AddDate(0, 0, day-1).Format(time.DateOnly), nil
}
