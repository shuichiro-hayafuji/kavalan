package main

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 外部接続なしで一つの質問から複数の案を照会する見本。
const expensePrice = `((?:[0-9]{1,9}|[0-9]{1,3}(?:,[0-9]{3}){1,2})万?)円`

var expenseCompare = regexp.MustCompile("^" + dateToken + "に(?:宿泊費|旅行費|臨時支出|予算外の支出)を" + expensePrice + "(?:か|と)" + expensePrice + "(?:払うなら|使うなら)[、 ]*" + dateToken + "まで(?:資金は足りる|の残高は|の手取りはどう変わる)[?？。]?$")

func compareExpenseStep(t consult.Turn, m []string) (string, error) {
	payment, through := consultationDate(t, m[1]), consultationDate(t, m[4])
	if payment == "" || through == "" || payment > through {
		return operation("Answer", "見通しの範囲で支払日とそれ以降の期限を指定してください。")
	}
	var amounts [2]int64
	for i, raw := range m[2:4] {
		n, _ := strconv.ParseInt(strings.ReplaceAll(strings.TrimSuffix(raw, "万"), ",", ""), 10, 64)
		if strings.HasSuffix(raw, "万") {
			n *= 10000
		}
		if n < 1 || n > 999999999 {
			return operation("Answer", "支出額は1円から999999999円までの範囲で指定してください。")
		}
		amounts[i] = n
	}
	if amounts[0] == amounts[1] {
		return operation("Answer", "比較する金額を二つ指定してください。")
	}
	switch len(t.History) {
	case 0:
		return operation("ExpenseTrial", map[string]any{"Version": t.Version, "Payment": payment, "Through": through, "Yen": amounts[0]})
	case 1:
		return operation("ExpenseTrial", map[string]any{"Version": t.Version, "Yen": amounts[1]})
	default:
		return operation("Answer", "二つの支出額を同じ支払日と期限で個別に比較しました。")
	}
}
