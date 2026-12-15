package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var addBudget = regexp.MustCompile(`^(?:((?:[0-9]{4}年)?[0-9]{1,2}月[0-9]{1,2}日)からの?)?未設定の([^、。0-9 ]{1,30}?)を(1日|日額|総額|初日に一括)([0-9]{1,9}|[0-9]{1,3}(?:,[0-9]{3}){1,2})円(?:で試算|にしたい|で追加|でお願い)?[？?。]?$`)

func addBudgetStep(t consult.Turn, m []string) (string, error) {
	switch len(t.History) {
	case 0:
		return operation("Query", consult.Query{Kind: "budget_slots", Start: t.Start, End: t.End, Category: m[2]})
	case 1:
		var selected consult.Selection
		if err := json.Unmarshal([]byte(t.History[0].Result), &selected); err != nil {
			return "", err
		}
		slots := selected.Slots
		if len(slots) == 0 {
			return operation("Answer", "この費目で期間全体が未設定の月はありません。登録済みの予算を確認してください。")
		}
		start := slots[0].Start
		if m[1] != "" {
			start = consultationDate(t, m[1])
			found := false
			for _, slot := range slots {
				if slot.Start == start {
					found = true
				}
			}
			if !found {
				return operation("Answer", "未設定の期間の開始日を指定してください。最初の候補は"+slots[0].Start+"です。")
			}
		} else if len(slots) != 1 {
			return operation("Answer", fmt.Sprintf("未設定の期間が%d件あります。開始日を含めて指定してください。例「%sから%s」", len(slots), slots[0].Start[:4]+"年"+slots[0].Start[5:7]+"月"+slots[0].Start[8:]+"日", t.Question))
		}
		amount, err := strconv.ParseInt(strings.ReplaceAll(m[4], ",", ""), 10, 64)
		if err != nil {
			return "", err
		}
		row := consult.NewBudgetRow{Category: m[2], Start: start, Mode: "rate", Yen: &amount}
		if m[3] == "総額" {
			row.Mode = "daily"
		}
		if m[3] == "初日に一括" {
			row.Mode = "dated"
			row.Payment = start
		}
		return operation("NewBudgetPreview", consult.NewBudgetPreview{Version: t.Version, Rows: []consult.NewBudgetRow{row}})
	default:
		return operation("Answer", "未設定の期間に予算を追加した場合の試算です。ほかの予算や入出金は変えていません。金額だけでも試し直せます。")
	}
}
