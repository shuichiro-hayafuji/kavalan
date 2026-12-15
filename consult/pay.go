package consult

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
	if splitNumber.MatchString(line) {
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

var monthlyPay = regexp.MustCompile(`^([^、。\s]{1,40}?)は毎月([1-9]|[12][0-9]|3[01])日に?(.+)$`)

func (s Snapshot) monthlyNet(q recurringInput) (recurringDraft, error) {
	ask := recurringDraft{Question: "毎月の入金は「給与は毎月15日に手取り12000円入金」のように、実際に口座に入る金額を指定してください。"}
	m := monthlyPay.FindStringSubmatch(narrowNumbers(q.Text))
	if m == nil || HasPayLabel(m[1]) || splitNumber.MatchString(narrowNumbers(q.Text)) {
		return ask, nil
	}
	net, ok := NetPayAmount(m[3])
	if !ok {
		return ask, nil
	}
	return s.recurring(recurringInput{q.Version, m[1] + "は毎月" + m[2] + "日に" + strconv.FormatInt(net, 10) + "円入金"})
}
