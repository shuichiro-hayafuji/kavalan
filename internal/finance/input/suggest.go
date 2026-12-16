package input

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/pay"
)

const DateToken = `((?:[0-9]{4}年)?[0-9]{1,2}月[0-9]{1,2}日|(?:[0-9]{4}/)?[0-9]{1,2}/[0-9]{1,2}|(?:[0-9]{4}-)?[0-9]{1,2}-[0-9]{1,2})`
const categoryToken = `([ぁ-んァ-ヶ一-龠ー]{1,24}?)`
const paymentLabel = `(の引き落と?し日?|の引落し?日?|の支払い?日)`
const amountToken = `([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)円`

var add = regexp.MustCompile(`^(?:` + DateToken + `[にの]?)?` + categoryToken + `(?:を|が|で)?` + amountToken + `(?:の|を)?(入金|出金|支払い|支払う|入る|引き落とし)(?:予定|する)?[。？]?$`)
var confirmEstimate = regexp.MustCompile(`^` + DateToken + `の` + categoryToken + `(?:を|は|が)(?:` + DateToken + `に)?(?:` + amountToken + `(入金|出金|支払い|引き落とし)で)?確定(?:した|する)?[。]?$`)
var nextMonth = regexp.MustCompile(`^(?:` + DateToken + `の)?` + categoryToken + paymentLabel + `?を翌月(?:([0-9]{1,2})日)?に(?:変更|移動|延期|ずらす|して)(?:する)?[。？]?$`)
var move = regexp.MustCompile(`^(?:` + DateToken + `の)?` + categoryToken + paymentLabel + `?を` + DateToken + `に(?:変更|移動|延期|ずらす|して)(?:する)?[。？]?$`)

func signedAmount(raw, direction string) (*int64, error) {
	n, err := strconv.ParseInt(strings.ReplaceAll(raw, ",", ""), 10, 64)
	if err != nil || n < 1 || n > 999999999 {
		return nil, application.ErrCandidate
	}
	if direction != "入金" && direction != "入る" {
		n = -n
	}
	return &n, nil
}

func Parse(text string, window application.ForecastWindow) (application.FactIntent, error) {
	if pay.HasPayLabel(text) {
		return parseNetIncome(text, window)
	}
	if serviceLetter.MatchString(text) {
		return parseService(text, window)
	}
	return parseJapanese(text, window)
}

func parseJapanese(text string, window application.ForecastWindow) (application.FactIntent, error) {
	text = Narrow(strings.Join(strings.Fields(text), ""))
	var intent application.FactIntent
	if RelativeYear.MatchString(text) {
		return intent, ErrSpecifyYear
	}
	var err error
	if v := add.FindStringSubmatch(text); v != nil && !strings.Contains(text, "確定") {
		intent.Category = v[2]
		intent.Date, err = FactDate(v[1], window)
		if err != nil {
			return intent, err
		}
		intent.Yen, err = signedAmount(v[3], v[4])
		return intent, err
	}
	intent.Update = true
	if v := nextMonth.FindStringSubmatch(text); v != nil && !strings.Contains(text, "確定") {
		intent.Category = v[2]
		intent.OriginalDate, err = FactDate(v[1], window)
		if err != nil {
			return intent, err
		}
		intent.DebitOnly = v[3] != ""
		day := 0
		if v[4] != "" {
			day, _ = strconv.Atoi(v[4])
			if day < 1 || day > 31 {
				return intent, ErrInvalidDate
			}
		}
		if intent.OriginalDate == "" {
			intent.NextMonthDay = &day
			return intent, nil
		}
		intent.Date, err = domain.FollowingMonth(intent.OriginalDate, day)
		if err != nil {
			return intent, ErrInvalidDate
		}
		return intent, nil
	}
	v := move.FindStringSubmatch(text)
	if strings.Contains(text, "確定") {
		intent.Confirm = true
		v = confirmEstimate.FindStringSubmatch(text)
	}
	if v == nil {
		return intent, application.ErrCandidate
	}
	intent.Category = v[2]
	intent.OriginalDate, err = FactDate(v[1], window)
	if err != nil {
		return intent, err
	}
	date := v[3]
	if !intent.Confirm {
		intent.DebitOnly = v[3] != ""
		date = v[4]
	}
	intent.Date, err = FactDate(date, window)
	if err != nil {
		return intent, err
	}
	if intent.Confirm && v[4] != "" {
		intent.Yen, err = signedAmount(v[4], v[5])
	}
	return intent, err
}
