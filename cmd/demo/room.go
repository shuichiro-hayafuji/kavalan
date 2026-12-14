package main

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var roomQuestion = regexp.MustCompile(`^(?:食費を(?:維持して|守って|変えずに)、?)?(?:` + dateToken + `からの)?(?:見込み入金を(?:除いて|含めて|除くと)、?)?(?:副業なしで)?(交際費|日用品)(?:は|に)(?:見込み入金を(?:除くと|含めると|除いて)、?)?(?:副業なしで)?いくら(?:まで)?使える[？?。]?$`)

func roomStep(t consult.Turn, m []string) (string, error) {
	if len(t.History) == 0 {
		date := t.Start
		if m[1] != "" {
			date = consultationDate(t, m[1])
			if date == "" {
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
	describe := func(limit consult.RoomLimit) string {
		if !limit.Feasible {
			return fmt.Sprintf("%sの残りを使わなくても%sまでに最初の補填が必要です。必要な手取りは全期間で%d円です。", r.Category, limit.Deadlines[0].Date, limit.MinimumTotal)
		}
		return fmt.Sprintf("今の%s予算からあと%d円使えます。", r.Category, limit.WithinBudget)
	}
	text := "食費など他の予算を維持すると、"
	if alt := r.WithoutIncome; alt != nil {
		text += "見込み入金を含めた場合は" + describe(r.RoomLimit) + "見込み入金を除くと、" + describe(*alt)
	} else {
		text += describe(r.RoomLimit)
	}
	return operation("Answer", text)
}
