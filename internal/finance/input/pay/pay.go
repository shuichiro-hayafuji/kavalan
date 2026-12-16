// Package pay は入金の説明から本人が明記した手取りだけを読み取る。
package pay

import (
	"regexp"
	"strconv"
	"strings"
)

// 額面や控除額を、口座に入る金額として使わない。
const grossPay = `(?:額面|総支給額?|支給総額|控除前|税引き?前|年収|月給|基本給|月額給与)`
const netPay = `(?:手取り額?|手取額?|差し?引き?支給額|振込額|振込金額|振り込み額|控除後|税引き?後)`
const payNumber = `([1-9][0-9]{0,2}(?:,[0-9]{3})+|[1-9][0-9]{0,8})(万?)円`

var payLabel = regexp.MustCompile(grossPay + "|" + netPay + `|控除額|源泉徴収|総支給|天引き`)
var payValues = regexp.MustCompile(`^(?:` + grossPay + `(?:は|が|の|:|：)?` + payNumber + `[、。])?` + netPay + `(?:は|が|の|:|：)?` + payNumber + `(?:の?入金|を受け取る|振込)?(?:予定|見込み|です)?。?$`)

const PayQuestion = "額面や控除額は入金に含めません。口座に入る手取り額を「賞与は手取り12000円」のように入力してください。"

func HasPayLabel(text string) bool {
	return payLabel.MatchString(strings.Join(strings.Fields(text), ""))
}

// NetPayAmount は本人が明記した手取りだけを返す。額面からの換算はしない。
func NetPayAmount(text string) (int64, bool) {
	line := narrowNumbers(text)
	if SplitDigits(line) {
		return 0, false
	}
	m := payValues.FindStringSubmatch(strings.Join(strings.Fields(line), ""))
	if m == nil {
		return 0, false
	}
	yen := func(n, unit string) int64 {
		value, err := strconv.ParseInt(strings.ReplaceAll(n, ",", ""), 10, 64)
		if err != nil || value <= 0 || value > 999999999 {
			return 0
		}
		if unit == "万" {
			value *= 10000
		}
		if value > 999999999 {
			return 0
		}
		return value
	}
	net := yen(m[3], m[4])
	if net == 0 || m[1] != "" && net > yen(m[1], m[2]) {
		return 0, false
	}
	return net, true
}

var separate = regexp.MustCompile(`[0-9０-９][[:space:]\p{Z}\x{0085}]+[0-9０-９]`)

// SplitDigits は空白を削る前に、別々の数が一つの金額にならないかを確認する。
func SplitDigits(text string) bool { return separate.MatchString(text) }

func narrowNumbers(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return '0' + r - '０'
		}
		if r == '，' {
			return ','
		}
		return r
	}, strings.TrimSpace(text))
}
