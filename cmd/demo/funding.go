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
	switch strings.TrimRight(q, "？?。") {
	case "見込み入金をすべて除くと副業はいくら必要", "見込み入金がすべて入らなかったら副業はいくら必要", "確定入金だけなら副業はいくら必要":
		if len(t.History) == 0 {
			return operation("Funding", consult.FundingRequest{Version: t.Version, ExcludeEstimatedIncome: true})
		}
		return fundingComparison(t.History[0].Result)
	}
	if m := delayQuestion.FindStringSubmatch(q); m != nil {
		return incomeStep(t, m)
	}
	if strings.Contains(q, "遅れ") || strings.Contains(q, "入らな") {
		return operation("Answer", "どの見込み入金ですか？ 例「4月15日の給与が4月18日に遅れたら副業はいくら必要？」")
	}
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

var delayQuestion = regexp.MustCompile(`^([0-9]{1,2}月[0-9]{1,2}日)の(給与|賞与|業務委託報酬)が(?:([0-9]{1,2}月[0-9]{1,2}日)に遅れたら|入らなかったら)、?副業はいくら必要[？?]?[。]?$`)

func incomeStep(t consult.Turn, m []string) (string, error) {
	parse := func(md string) string {
		d, e := time.Parse("2006年1月2日", "2032年"+md)
		if e != nil {
			return ""
		}
		return d.Format(time.DateOnly)
	}
	original, after := parse(m[1]), parse(m[3])
	if original < t.Start || original > t.End || m[3] != "" && (after <= original || after > t.End) {
		return operation("Answer", "元の入金日と、それより後の入金日を予測期間内で指定してください。")
	}
	if len(t.History) == 0 {
		return operation("Query", consult.Query{Kind: "estimated_income", Category: m[2], Start: original, End: original})
	}
	if len(t.History) == 1 {
		var selection consult.Selection
		if err := json.Unmarshal([]byte(t.History[0].Result), &selection); err != nil {
			return "", err
		}
		if len(selection.Facts) != 1 {
			return operation("Answer", "該当する見込み入金を一つに特定できません。「副業と支払いを試算」から入金を選んでください。")
		}
		return operation("Funding", consult.FundingRequest{Version: t.Version, Delays: []consult.IncomeDelay{{FactID: selection.Facts[0].ID, Date: after, Exclude: m[3] == ""}}})
	}
	return fundingComparison(t.History[1].Result)
}

func fundingComparison(raw string) (string, error) {
	var r consult.FundingResult
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("予算込みで必要な手取りは、現行の%d円から試算では%d円になります。", r.Current.Total, r.Proposed.Total)
	if r.ExcludeEstimatedIncome {
		if r.ExcludedCount == 0 {
			return operation("Answer", "対象期間に除外する見込み入金はありません。予算込みの必要額と期限は現行と同じです。")
		}
		msg = fmt.Sprintf("見込み入金%d件をすべて除き、確定入金と生活費の予算を残しました。", r.ExcludedCount) + msg
	}
	if len(r.Proposed.Deadlines) > 0 {
		msg += "試算後の最初の不足日は" + r.Proposed.Deadlines[0].Date + "です。"
	} else {
		msg += "試算後の日末残高に不足はありません。"
	}
	return operation("Answer", msg+"元の入金予定は変更していません。")
}
