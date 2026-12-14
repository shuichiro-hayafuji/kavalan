package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var moveQuestion = regexp.MustCompile(`^(食費|日用品|交際費)(の|を)([0-9]+)円を([0-9]{1,2})月([0-9]{1,2})日(払い|引落)にしたら副業は[？?]?$`)

func fundingStep(t consult.Turn) (string, error) {
	q := strings.ReplaceAll(strings.TrimSpace(t.Question), ",", "")
	if len(t.History) == 0 {
		switch strings.TrimRight(q, "？?。") {
		case "副業はいつまでにいくら必要", "副業はいくら必要", "副業はいつ必要", "副業はいつから必要":
			return operation("Funding", consult.FundingRequest{Version: t.Version})
		}
		m := moveQuestion.FindStringSubmatch(q)
		if m == nil {
			return operation("Answer", "「副業はいくら必要？」または「日用品の5200円を5月10日払いにしたら副業は？」と入力してください。最短入金日や手数料は資金繰り画面で指定できます。")
		}
		return operation("Query", consult.Query{Kind: "budgets", Category: m[1], Start: t.Start, End: t.Start})
	}
	var r consult.FundingResult
	last := t.History[len(t.History)-1]
	if e := json.Unmarshal([]byte(last.Result), &r); e != nil {
		return "", e
	}
	if len(r.Current.Periods) > 0 {
		if len(r.Moves) == 0 {
			return operation("Answer", "予算を含め、日末残高が不足する分を期限ごとに集計しました。")
		}
		return operation("Answer", "最初の期間の予算から、手数料なしで指定日に支払う場合を比較しました。")
	}
	var selection consult.Selection
	if e := json.Unmarshal([]byte(last.Result), &selection); e != nil {
		return "", e
	}
	m := moveQuestion.FindStringSubmatch(q)
	if m == nil {
		return "", consult.ErrStep
	}
	n, err := strconv.ParseInt(m[3], 10, 64)
	month, _ := strconv.Atoi(m[4])
	day, _ := strconv.Atoi(m[5])
	when := fmt.Sprintf("2032-%02d-%02d", month, day)
	if _, e := time.Parse(time.DateOnly, when); e == nil && when <= t.End && err == nil && n > 0 {
		for _, b := range selection.Budgets {
			end := b.End
			if b.Mode == "dated" {
				end = b.Payment
			}
			if b.Category == m[1] && b.Mode != "unknown" && n <= b.Limit-b.Spent && when > end {
				return operation("Funding", consult.FundingRequest{Version: t.Version, Moves: []consult.Deferral{{BudgetID: b.ID, Amount: n, Payment: when}}})
			}
		}
	}
	return operation("Answer", "未使用の予算額と、元の支払日または日割り最終日より後の引落日を確認してください。")
}
