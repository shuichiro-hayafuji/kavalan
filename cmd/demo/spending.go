package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var spendingQuestion = regexp.MustCompile(`^(?:(今月と翌月|今期と次期|今月|今期)|(` + calendar.String() + `)から(` + calendar.String() + `)まで)の(?:(.+?)の)?(?:購入実績とカード引落|カード利用と引落)(?:を比較|を比べて|を教えて|は)?[？?。]?$`)

func spendingStep(t consult.Turn, m []string) (string, error) {
	category := m[4]
	if category == "全費目" {
		category = ""
	}
	query := consult.Query{Kind: "spending_period", Start: t.Start, End: t.Start, Category: category}
	if m[2] != "" {
		query.Kind = "spending"
		query.Start, query.End = consultationDate(t, m[2]), consultationDate(t, m[3])
		if query.Start == "" || query.End == "" || query.Start > query.End {
			return operation("Answer", "対象期間の開始日と終了日を確認してください。")
		}
	}
	if len(t.History) == 0 {
		return operation("Query", query)
	}
	both := m[1] == "今月と翌月" || m[1] == "今期と次期"
	var lines string
	for _, step := range t.History {
		var result consult.Selection
		if err := json.Unmarshal([]byte(step.Result), &result); err != nil {
			return "", err
		}
		if both && len(t.History) == 1 {
			if result.End < t.End {
				end, e := time.Parse(time.DateOnly, result.End)
				if e != nil {
					return "", e
				}
				query.Start = end.AddDate(0, 0, 1).Format(time.DateOnly)
				query.End = query.Start
				return operation("Query", query)
			}
			lines = "翌期は見通しの対象外です。"
		}
		for _, row := range result.Spending {
			if row.Count == 0 && row.DueCount == 0 {
				lines += row.Start + "〜" + row.End + "の該当記録はありません。"
				continue
			}
			lines += fmt.Sprintf("%s〜%sの購入実績は%d円（カード利用%d円）、登録した購入に対応するカード引落は%d円（うち見込み%d円）です。", row.Start, row.End, row.Purchases, row.Used, row.Due, row.EstimatedDue)
		}
	}
	return operation("Answer", lines+"引落は購入実績に加算していません。")
}
