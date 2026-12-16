package main

import (
	"encoding/json"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func scheduleReader(q *msgraph.Queue) consult.ScheduleReader {
	return func(date string) (consult.ScheduleSummary, error) {
		days, err := q.Days()
		if err != nil {
			return consult.ScheduleSummary{}, err
		}
		var result consult.ScheduleSummary
		for _, d := range days {
			if d.Preview.Date != date {
				continue
			}
			result.Plans++
			for _, decision := range d.Preview.Plan.Decisions {
				if decision.When == nil {
					result.Unplaced++
				} else {
					result.Placed++
				}
			}
		}
		return result, nil
	}
}

// ローカルでは照会を1件ずつ要求し、業務側で計算した要約をそのまま表示する。
func simulateDay(t consult.Turn) (string, error) {
	if len(t.DaySkills) == 0 {
		return operation("Answer", "日付をYYYY-MM-DDで1日だけ指定し、食事・体重・予定から確認する項目を教えてください。")
	}
	if len(t.History) < len(t.DaySkills) {
		return operation("DayRead", t.DaySkills[len(t.History)])
	}
	lines := []string{t.DaySkills[0].Date + "の記録です。"}
	for _, x := range t.History {
		var result string
		if json.Unmarshal([]byte(x.Result), &result) != nil {
			return "", consult.ErrStep
		}
		lines = append(lines, result)
	}
	return operation("Answer", strings.Join(lines, "\n"))
}
