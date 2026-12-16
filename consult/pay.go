package consult

import (
	"regexp"
	"strconv"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/pay"
)

const PayQuestion = pay.PayQuestion

func HasPayLabel(s string) bool           { return pay.HasPayLabel(s) }
func NetPayAmount(s string) (int64, bool) { return pay.NetPayAmount(s) }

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
