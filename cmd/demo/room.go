package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var roomQuestion = regexp.MustCompile(`^(?:食費を(?:維持して|守って|変えずに)、?)?(?:([0-9]{1,2}月[0-9]{1,2}日)からの)?(?:副業なしで)?(交際費|日用品)(?:は|に)(?:副業なしで)?いくら(?:まで)?使える[？?。]?$`)

func roomStep(t consult.Turn, m []string) (string, error) {
	if len(t.History) == 0 {
		date := t.Start
		if m[1] != "" {
			d, e := time.Parse("2006年1月2日", "2032年"+m[1])
			date = d.Format(time.DateOnly)
			if e != nil || date < t.Start || date > t.End {
				return operation("Answer", "対象期間内の日付を指定してください。")
			}
		}
		return operation("Query", consult.Query{Kind: "budget_refs", Category: m[2], Start: date, End: date})
	}
	if len(t.History) == 1 {
		var selected consult.Selection
		if e := json.Unmarshal([]byte(t.History[0].Result), &selected); e != nil {
			return "", e
		}
		if len(selected.Refs) != 1 {
			return operation("Answer", "対象の予算を一つに絞れません。費目と期間を確認してください。")
		}
		return operation("Room", consult.RoomRequest{Version: t.Version, BudgetID: selected.Refs[0].ID})
	}
	var r consult.SpendingRoom
	if e := json.Unmarshal([]byte(t.History[1].Result), &r); e != nil {
		return "", e
	}
	if !r.Feasible {
		return operation("Answer", fmt.Sprintf("食費などを維持すると、%sの残りを使わなくても%sまでに最初の補填が必要です。必要な手取りは全期間で%d円です。", r.Category, r.Deadlines[0].Date, r.MinimumTotal))
	}
	note := ""
	if r.EstimatedIncomes > 0 {
		note = "見込み入金を含む試算です。"
	}
	return operation("Answer", fmt.Sprintf("食費などの予算を維持すると、今の%s予算のうち、日末残高をマイナスにせずに使えるのはあと%d円です。%s", r.Category, r.WithinBudget, note))
}
