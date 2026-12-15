package main

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var dailyQuestion = regexp.MustCompile(`^(?:` + dateToken + `からの)?(食費|日用品|交際費)(?:の残り|の残額)?(?:は|を)(?:あと|残り)?(?:1日(?:あたり)?いくら(?:まで)?使える|毎日いくら使える|日割り(?:で|にして)(?:教えて|見せて)?|日ごとにいくら使える)[？?。]?$`)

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
		if len(limit.WithinDaily) > 0 {
			return fmt.Sprintf("予算内であと%d円、%sは%d円まで使えます。", limit.WithinBudget, limit.WithinDaily[0].Start, limit.WithinDaily[0].Yen)
		}
		return fmt.Sprintf("今の%s予算からあと%d円使えます。", r.Category, limit.WithinBudget)
	}
	text := "他の予算を維持すると、"
	if len(r.BudgetDaily) > 0 {
		days := 0
		for _, rate := range r.BudgetDaily {
			days += rate.Days
		}
		text = fmt.Sprintf("%sの残り%d円を%d日間に分けると、初日は%d円です。他の予算を維持すると、", r.Category, r.Remaining, days, r.BudgetDaily[0].Yen)
	} else if dailyQuestion.MatchString(t.Question) {
		text = "この予算は一括払いです。登録済みの支払日で計算します。"
	}
	if alt := r.WithoutIncome; alt != nil {
		text += "見込み入金を含めた場合は" + describe(r.RoomLimit) + "見込み入金を除くと、" + describe(*alt)
	} else {
		text += describe(r.RoomLimit)
	}
	if r.Unknown.Debit+r.Unknown.MissingAmount > 0 {
		text += "未確認の出金や金額不明の取引を反映すると、使える額が減る可能性があります。"
	}
	return operation("Answer", text)
}
