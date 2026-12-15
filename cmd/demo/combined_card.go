package main

import (
	"encoding/json"
	"regexp"
	"strconv"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 実モデルを使わないデモでも照会→変更案→振替の順に同じ操作を送る。
var combinedCardQuestion = regexp.MustCompile(`^(食費|日用品|交際費)を([0-9]{1,9})円に(?:して)?[、 ]*(食費|日用品|交際費)(?:のうち|から)?([0-9]{1,9})円を(` + calendar.String() + `)のカード引(?:落|き落とし)に(?:回すと|したら)(?:、手数料([0-9]{1,9})円)?[？?。]?$`)

func combinedCardStep(t consult.Turn, m []string) (string, error) {
	n := len(t.History)
	if n < 2 {
		return operation("Query", consult.Query{Kind: "budget_refs", Start: t.Start, End: t.Start, Category: m[1+2*n]})
	}
	if n > 3 {
		return operation("Answer", "振替前後の不足額と入金期限を比較できます。")
	}
	var selected consult.Selection
	if err := json.Unmarshal([]byte(t.History[n-2].Result), &selected); err != nil {
		return "", err
	}
	if len(selected.Refs) != 1 {
		return operation("Answer", "今期の対象費目を一つに絞れません。予算を確認してください。")
	}
	id := selected.Refs[0].ID
	if n == 2 {
		limit, _ := strconv.ParseInt(m[2], 10, 64)
		return operation("Preview", consult.Preview{Version: t.Version, Changes: []consult.Change{{ID: id, Limit: &limit}}})
	}
	var comparison consult.Comparison
	if err := json.Unmarshal([]byte(t.History[2].Result), &comparison); err != nil {
		return "", err
	}
	if len(comparison.Differences) == 0 {
		return operation("Answer", "現行予算と同額です。予算を変えずにカード払いだけを試算しますか？")
	}
	amount, _ := strconv.ParseInt(m[4], 10, 64)
	fee, _ := strconv.ParseInt(m[6], 10, 64)
	return operation("CardPreview", consult.CardPreview{Version: t.Version, BudgetID: id, Amount: amount, Fee: fee, Payment: consultationDate(t, m[5])})
}
