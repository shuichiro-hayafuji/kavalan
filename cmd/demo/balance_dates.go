package main

import (
	"encoding/json"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"regexp"
	"strings"
)

var periodCashQuestion = regexp.MustCompile(`^(?:` + dateToken + `から` + dateToken + `までの)?((?:家計)?期間別の(?:収支|資金繰り|入出金と予算|不足日|資金不足|不足額)|資金繰りの内訳)(?:は|を比較|を教えて|を比較して|を見せて)?[？?。]?$`)

var balanceQuestion = regexp.MustCompile(`^(?:` + dateToken + `から` + dateToken + `までの)?((?:(?:暦?月末|家計期間末|期末|給料日前日|給料日の前日)(?:と|、)?)+)の残高(?:は|を比較|を教えて|を比較して)?[？?。]?$`)

func balanceStep(t consult.Turn, m []string) (string, error) {
	start, end := t.Start, t.End
	if m[1] != "" {
		start, end = consultationDate(t, m[1]), consultationDate(t, m[2])
		if start == "" || end == "" || start > end {
			return operation("Answer", "予測期間内で開始日と終了日を指定してください。")
		}
	}
	var kinds []string
	if strings.Contains(m[3], "期間別") || m[3] == "資金繰りの内訳" {
		kinds = append(kinds, "period_cash")
	}
	if strings.Contains(m[3], "月末") {
		kinds = append(kinds, "month_ends")
	}
	if strings.Contains(m[3], "期末") || strings.Contains(m[3], "期間末") {
		kinds = append(kinds, "period_ends")
	}
	if strings.Contains(m[3], "給料日") {
		kinds = append(kinds, "before_paydays")
	}
	if n := len(t.History); n < len(kinds) {
		return operation("Query", consult.Query{Kind: kinds[n], Start: start, End: end})
	}
	var answers []string
	for i, k := range kinds {
		var r consult.Selection
		if e := json.Unmarshal([]byte(t.History[i].Result), &r); e != nil {
			return "", e
		}
		if r.BalanceDates == nil {
			return "", consult.ErrStep
		}
		if k == "period_cash" && strings.Contains(m[3], "不足") {
			return operation("Answer", r.BalanceDates.RiskSummary())
		}
		answers = append(answers, consult.BalanceDateTitle(k)+"\n"+r.BalanceDates.Description(k))
	}
	return operation("Answer", strings.Join(answers, "\n\n"))
}

var balanceExpenseQuestion = regexp.MustCompile("^" + dateToken + "まで(?:に|の|、)?(?:未確認|確認待ち)の(?:出金|支出)(?:も|を)含めると[、 ]*(?:副業|手取り|副業の手取り)は(?:いくら必要|いくら必要ですか)[？?。]?$")

func balanceExpenseStep(t consult.Turn, raw string) (string, error) {
	end := consultationDate(t, raw)
	if end == "" {
		return operation("Answer", "予測期間内の期限を西暦から指定してください。")
	}
	switch len(t.History) {
	case 0:
		return operation("Query", consult.Query{Kind: "period_cash", Start: t.Start, End: end})
	case 1:
		var r consult.Selection
		if err := json.Unmarshal([]byte(t.History[0].Result), &r); err != nil || r.BalanceDates == nil || r.BalanceDates.Through != end {
			return "", consult.ErrStep
		}
		return operation("BalanceExpenses", map[string]string{"Version": t.Version, "Through": r.BalanceDates.Through})
	default:
		return operation("Answer", "どちらも現在の予算と見込み入金を含む試算です。日付や金額が不明な支出と未確認の入金は含めていません。")
	}
}
