package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var addBudget = regexp.MustCompile(`^(?:((?:[0-9]{4}年)?[0-9]{1,2}月[0-9]{1,2}日)からの?)?未設定の([^、。0-9 ]{1,30}?)を(1日|日額|総額|初日に一括)?([0-9]{1,9}|[0-9]{1,3}(?:,[0-9]{3}){1,2})円(?:で試算|にしたい|で追加|でお願い)?[？?。]?$`)

func parseBudgetRows(question string) [][]string {
	parts := strings.Split(strings.TrimSpace(question), "、")
	if len(parts) > 5 {
		return nil
	}
	var rows [][]string
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if i > 0 {
			part = "未設定の" + strings.TrimPrefix(part, "未設定の")
		}
		m := addBudget.FindStringSubmatch(part)
		if m == nil {
			return nil
		}
		rows = append(rows, m)
	}
	return rows
}

// 1費目ずつ未設定の期間だけを照会し、全費目に共通する期間を使う。
func addBudgetStep(t consult.Turn, rows [][]string) (string, error) {
	if len(t.History) > len(rows) {
		return operation("Answer", "未設定の期間に予算を追加した場合の試算です。まだ反映していません。調整する費目と金額を続けて指定できます。")
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row[2]] {
			return operation("Answer", "同じ費目は一度だけ指定してください。")
		}
		seen[row[2]] = true
	}
	if len(t.History) < len(rows) {
		return operation("Query", consult.Query{Kind: "budget_slots", Start: t.Start, End: t.End, Category: rows[len(t.History)][2]})
	}
	counts := map[string]int{}
	var starts []string
	for _, x := range t.History {
		var selected consult.Selection
		if err := json.Unmarshal([]byte(x.Result), &selected); err != nil {
			return "", err
		}
		for _, slot := range selected.Slots {
			counts[slot.Start]++
			if counts[slot.Start] == len(rows) {
				starts = append(starts, slot.Start)
			}
		}
	}
	if len(starts) == 0 {
		return operation("Answer", "指定した費目すべてで期間全体が未設定の月はありません。登録済みの予算を確認してください。")
	}
	start := starts[0]
	if rows[0][1] != "" {
		start = consultationDate(t, rows[0][1])
		if counts[start] != len(rows) {
			return operation("Answer", "未設定の期間の開始日を指定してください。最初の候補は"+starts[0]+"です。")
		}
	}
	q := consult.NewBudgetPreview{Version: t.Version}
	for _, m := range rows {
		amount, err := strconv.ParseInt(strings.ReplaceAll(m[4], ",", ""), 10, 64)
		if err != nil {
			return "", err
		}
		row := consult.NewBudgetRow{Category: m[2], Start: start, Mode: "rate", Yen: &amount}
		switch m[3] {
		case "":
			row.Mode = "hold"
		case "総額":
			row.Mode = "daily"
		case "初日に一括":
			row.Mode = "dated"
			row.Payment = start
		}
		q.Rows = append(q.Rows, row)
	}
	if rows[0][1] == "" && len(starts) > 1 {
		choices := consult.ChooseBudgetPeriods{Version: t.Version}
		for _, row := range q.Rows {
			choices.Rows = append(choices.Rows, consult.RepeatedBudgetRow{Category: row.Category, Mode: row.Mode, Yen: row.Yen})
		}
		return operation("ChooseBudgetPeriods", choices)
	}
	return operation("NewBudgetPreview", q)
}
