package main

import (
	"encoding/json"
	"regexp"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var recurringQuestion = regexp.MustCompile(`^(?:(今月と翌月|今期と次期|先月と今月|前期と今期|今月|今期|来月|翌月|次期)|(` + calendar.String() + `)を含む期間)の(?:(.+?)の)?(?:固定費|継続支出|月額サービス|サブスク)(?:の増減(?:理由)?は?|の内訳は?|が増えたのはなぜ|が減ったのはなぜ|を比較|を比べて|はいくら|を教えて|は)?[？?。]?$`)

func recurringStep(t consult.Turn, m []string) (string, error) {
	q := consult.Query{Kind: "recurring_change", Start: t.Start, End: t.Start, Category: m[3]}
	if q.Category == "全費目" {
		q.Category = ""
	}
	if m[2] != "" {
		q.Start = consultationDate(t, m[2])
		q.End = q.Start
	}
	next := m[1] == "今月と翌月" || m[1] == "今期と次期" || m[1] == "来月" || m[1] == "翌月" || m[1] == "次期"
	if len(t.History) == 0 {
		if next {
			q.Kind = "recurring_period"
		}
		return operation("Query", q)
	}
	var result consult.Selection
	if err := json.Unmarshal([]byte(t.History[len(t.History)-1].Result), &result); err != nil {
		return "", err
	}
	if next && len(t.History) == 1 {
		if result.End >= t.End {
			return operation("Answer", "次期は見通しの対象外です。")
		}
		end, err := time.Parse(time.DateOnly, result.End)
		if err != nil {
			return "", err
		}
		q.Start = end.AddDate(0, 0, 1).Format(time.DateOnly)
		q.End = q.Start
		return operation("Query", q)
	}
	if result.Recurring == nil {
		return operation("Answer", "継続予定を確認できませんでした。")
	}
	return operation("Answer", result.Recurring.Description()+"繰り返し予定のみが対象です。利用額と決済額は合算しません。")
}
