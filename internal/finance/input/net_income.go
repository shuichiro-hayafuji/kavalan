package input

import (
	"errors"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

var errNetPay = errors.New(consult.PayQuestion)
var incomeLine = regexp.MustCompile(`^(?:` + DateToken + `[のに]?)?(給与|給料|賞与|ボーナス|サインオンボーナス|入社一時金|業務委託報酬|報酬|副業収入|副業|追加収入|手当)(?:は|の|で|が|、)?(.+)$`)
var confirmedNet = regexp.MustCompile(`^(?:` + DateToken + `に)?(.+)で確定(?:した|する)?。?$`)
var splitPayDigit = regexp.MustCompile(`[0-9][[:space:]　]+[0-9]`)

// モデルが金額を一つだけ選んでも、額面と手取りを原文全体で区別する。
func parseNetIncome(line string, window application.ForecastWindow) (application.FactIntent, error) {
	var v application.FactIntent
	if splitPayDigit.MatchString(Narrow(line)) {
		return v, errNetPay
	}
	m := incomeLine.FindStringSubmatch(Narrow(strings.Join(strings.Fields(line), "")))
	if m == nil {
		return v, errNetPay
	}
	value := m[3]
	confirmation := confirmedNet.FindStringSubmatch(value)
	if confirmation != nil {
		if m[1] == "" || strings.Contains(confirmation[2], "予定") || strings.Contains(confirmation[2], "見込み") {
			return v, errNetPay
		}
		value = confirmation[2]
	}
	amount, ok := consult.NetPayAmount(value)
	if !ok {
		return v, errNetPay
	}
	date, err := FactDate(m[1], window)
	if err != nil {
		return v, err
	}
	v = application.FactIntent{Category: m[2], Date: date, Yen: &amount, NetIncome: true}
	if confirmation != nil {
		v.Update, v.Confirm, v.OriginalDate = true, true, date
		if confirmation[1] != "" {
			v.Date, err = FactDate(confirmation[1], window)
		}
	}
	return v, err
}
