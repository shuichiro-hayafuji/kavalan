package dayplan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// 48e9dfc の日別と週次の結果に合わせる。うるう日、週の両端、期限なし、重複の順序を含む。
func TestPreferenceParity(t *testing.T) {
	h := sha256.New()
	write := json.NewEncoder(h)
	start, _ := time.Parse(time.DateOnly, "2032-02-23")
	key := func(offset int) string { return start.AddDate(0, 0, offset).Format(time.DateOnly) }
	for from := -1; from <= 7; from++ {
		for _, length := range []int{-1, 0, 1, 6} {
			end := ""
			if length >= 0 {
				end = key(from + length)
			}
			for _, mode := range []Priority{Pause, Medium, Low} {
				for _, reverse := range []bool{true, false} {
					rules := []Preference{{"散歩", key(-2), key(4), Pause}, {"散歩", key(from), end, mode}, {"打合せ", key(-1), "", Pause}}
					if reverse {
						rules[0], rules[1] = rules[1], rules[0]
					}
					p := Preferences{Rules: rules}
					paused := 0
					for i := 0; i < 7; i++ {
						d := day()
						d.Date = key(i)
						effective, applied, err := p.Apply(d)
						if err != nil {
							t.Fatal(err)
						}
						if effective.Activities[0].Title != "散歩" {
							paused++
						}
						if err := write.Encode([]any{effective, applied}); err != nil {
							t.Fatal(err)
						}
					}
					w := WeekInput{Start: key(0), Title: "散歩", Desired: 7, Minutes: 15, Free: 105}
					a, err := w.Recommend(p, Choices{}, nil, nil)
					if err != nil || a.Paused != paused || a.Suggested != 7-paused {
						t.Fatal(a, err)
					}
					if err := write.Encode(a); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "ead91d56c804b69f2671bbe5d9442395859fa017b4dd317c41db5220c866e7f1" {
		t.Fatal(got)
	}
}
