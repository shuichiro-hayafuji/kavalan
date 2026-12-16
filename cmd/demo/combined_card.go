package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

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

var revisePreviousCard = regexp.MustCompile(`^(?:さっき|直前|先ほど)の(?:試算|案)で[、 ]*(?:カード払いを([0-9]{1,9})円にして[、 ]*)?手数料(?:は|を)?(なし|[0-9]{1,9}円)(?:にして|で|なら)?(?:[、 ]*見込み入金を(含めて|除いて))?(?:再計算して|計算して)?[？?。]?$`)

func revisePreviousStep(t consult.Turn, m []string) (string, error) {
	var last struct{ Card *consult.CardPreview }
	if len(t.Previous) == 0 || json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &last) != nil || last.Card == nil {
		return operation("Answer", "直前のカード払いの試算がありません。先に予算案と振替条件を指定してください。")
	}
	if len(t.History) > 0 {
		return operation("Answer", "直前の予算案を使い、指定された条件を変更しました。")
	}
	var fee int64
	if m[2] != "なし" {
		fee, _ = strconv.ParseInt(strings.TrimSuffix(m[2], "円"), 10, 64)
	}
	q := consult.CardRevision{Version: t.Version, Fee: &fee}
	if m[1] != "" {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		q.Amount = &n
	}
	if m[3] != "" {
		exclude := m[3] == "除いて"
		q.ExcludeEstimatedIncome = &exclude
	}
	return operation("ReviseCard", q)
}
