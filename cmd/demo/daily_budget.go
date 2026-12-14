package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

const dailyAmount = `([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)`

var dailyBudgetQuestion = regexp.MustCompile(`^(?:` + dateToken + `からの?)?(食費|交際費|日用品)(?:の予算)?(?:を|は)(?:1日(?:あたり)?|毎日|日額) *` + dailyAmount + `円(?:にしたい|にして|にしたら|で試算して|にすると|なら|に)?(?:、?副業(?:は|で)いくら必要)?[？?。]?$`)
var dailyFollow = regexp.MustCompile(`^(?:1日(?:あたり)?|毎日|日額)? *` + dailyAmount + `円?(?:なら|にしたら|にして|で試算して)?[？?。]?$`)
var dailyMarker = regexp.MustCompile(`(?:^|[^0-9])1日(?:あたり)?|毎日|日額`)

type dailyTarget struct{ category, start, amount, id string }

func dailyInput(t consult.Turn) (dailyTarget, bool) {
	q := strings.TrimSpace(t.Question)
	if m := dailyBudgetQuestion.FindStringSubmatch(q); m != nil {
		start := t.Start
		if m[1] != "" {
			start = consultationDate(t, m[1])
		}
		return dailyTarget{category: m[2], start: start, amount: m[3]}, true
	}
	if m := dailyFollow.FindStringSubmatch(q); m != nil && len(t.Previous) > 0 {
		var prior struct{ Daily *consult.DailyConversion }
		if json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &prior) == nil && prior.Daily != nil {
			d := prior.Daily
			return dailyTarget{category: d.Category, start: d.Start, amount: m[1], id: d.BudgetID}, true
		}
	}
	return dailyTarget{}, false
}

func dailyBudgetStep(t consult.Turn, target dailyTarget) (string, error) {
	answer := func(msg string) (string, error) { return operation("Answer", msg) }
	n, e := strconv.ParseInt(strings.ReplaceAll(target.amount, ",", ""), 10, 64)
	if e != nil || n > 9999999 || target.start == "" {
		return answer("対象期間と1日分の金額を確認してください。")
	}
	switch len(t.History) {
	case 0:
		return operation("Query", consult.Query{Kind: "policies", Category: target.category, Start: target.start, End: target.start})
	case 1:
		var selected consult.Selection
		if err := json.Unmarshal([]byte(t.History[0].Result), &selected); err != nil {
			return "", err
		}
		if len(selected.Budgets) != 1 {
			return answer("対象の日割り予算を一つ指定してください。")
		}
		b := selected.Budgets[0]
		if b.Mode != "daily" || b.End > t.End || target.id != "" && b.ID != target.id {
			return answer("対象期間内に収まる日割りの予算を指定してください。")
		}
		if start := max(t.Start, b.Start); start != target.start {
			return answer(start + "からの日額を指定してください。期間途中で日額を変える試算には対応していません。")
		}
		return operation("DailyPreview", consult.DailyPreview{Version: t.Version, BudgetID: b.ID, Yen: &n})
	}
	var c consult.Comparison
	if err := json.Unmarshal([]byte(t.History[1].Result), &c); err != nil {
		return "", err
	}
	d := c.Daily
	if d == nil {
		return answer("日割りの条件を確認してください。")
	}
	msg := fmt.Sprintf("%sの利用済み%d円に、1日%d円の%d日分を加えると、期間予算は%d円です。", d.Category, d.Spent, d.Yen, d.Days, d.Limit)
	if len(c.Differences) == 0 {
		msg += "現行の予算と同額です。"
	}
	if a := c.Impact.Proposed; a.Total > 0 {
		msg += fmt.Sprintf("最初の補填期限は%sです。%sまでの全期間で手取り%d円が必要です。", a.FirstDeadline, c.Impact.Through, a.Total)
	} else {
		msg += "日末の不足を補う追加収入は不要です。"
	}
	return answer(msg)
}
