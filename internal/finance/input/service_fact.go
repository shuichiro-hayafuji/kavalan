package input

import (
	"errors"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

var serviceLetter = regexp.MustCompile(`[a-zA-Zａ-ｚＡ-Ｚ]`)
var serviceLine = regexp.MustCompile(`^(?:` + strings.ReplaceAll(DateToken, "[0-9]", "[0-9０-９]") + `[にの]?)?[ 　]*([a-zA-Zａ-ｚＡ-Ｚぁ-んァ-ヶ一-龠ー0-9０-９][a-zA-Zａ-ｚＡ-Ｚぁ-んァ-ヶ一-龠ー0-9０-９ .・&+　-]{0,47}?)[ 　]*` + paymentLabel + `?([をがでは])(.+)$`)
var serviceTail = regexp.MustCompile(`^[ 　]*[a-zA-Zａ-ｚＡ-Ｚ0-9０-９]`)
var serviceAmount = regexp.MustCompile(`[a-zA-Zａ-ｚＡ-Ｚ][ 　]*[0-9０-９,，]+円`)
var serviceDate = regexp.MustCompile(`[0-9]+[年月日]|[0-9]+[-/][0-9]+`)
var errServiceBoundary = errors.New("サービス名と金額を「Studio 365を900円支払い」のように「を」で区切ってください。")

// 空白や全角数字を変換する前に、費目の範囲だけを原文から取り出す。
func serviceParts(line string) ([]string, bool) {
	m := serviceLine.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil || !serviceLetter.MatchString(m[2]) {
		return nil, false
	}
	return m, true
}

func parseService(line string, w application.ForecastWindow) (application.FactIntent, error) {
	m, ok := serviceParts(line)
	if !ok {
		return application.FactIntent{}, errServiceBoundary
	}
	name := m[2]
	if serviceDate.MatchString(Narrow(name)) || paid.MatchString(name) || RelativeYear.MatchString(name) || strings.Contains(name, "確定") || splitPayDigit.MatchString(Narrow(m[5])) {
		return application.FactIntent{}, application.ErrCandidate
	}
	// 日付と金額の妥当性、確定の条件は既存の入力と同じ規則で確認する。
	prefix := m[1]
	if prefix != "" {
		prefix += "の"
	}
	v, e := parseJapanese(prefix+"利用料"+m[3]+m[4]+m[5], w)
	if e != nil {
		return application.FactIntent{}, e
	}
	if v.Category != "利用料" {
		return application.FactIntent{}, application.ErrCandidate
	}
	v.Category = name
	return v, nil
}
