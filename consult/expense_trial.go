package consult

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// 金額だけの訂正では支払日と照会期限を維持する。前の試算結果は加算しない。
type expenseTrial struct {
	label, day, end string
	amount          int64
}

const trialYen = "(" + cardYen + "(?:万)?)円"

var trialStart = regexp.MustCompile(`^(?:(` + availabilityDate + `)まで(?:の残高)?[、 ]*)?(?:(` + availabilityDate + `)に)?(旅行費|旅費|臨時支出|追加支出|予算外の支出)(?:を|が|に|は)?` + trialYen + `(?:を)?(?:払ったら|支払ったら|使ったら|かかると|かかったら|で試算して|試算して|にして|なら|追加したら)?(?:[、 ]*(` + availabilityDate + `)までの残高(?:は)?)?$`)
var trialAmount = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 ]*` + trialYen + `(?:なら|だと|にして|で試算して)?$`)
var trialDay = regexp.MustCompile(`^(?:支払日(?:は|を)?)?(` + availabilityDate + `)(?:に|なら|に変更)?$`)
var trialEnd = regexp.MustCompile(`^(` + availabilityDate + `)まで(?:なら|の残高は)?$`)

func (s Snapshot) askExpense(raw string, prior expenseTrial, balance balanceContext) (Reply, expenseTrial, bool, error) {
	if len(raw) > 512 {
		return Reply{}, expenseTrial{}, false, nil
	}
	q := narrowNumbers(raw)
	r := Reply{Version: s.Version, LocalPreview: true}
	x := prior
	var amount string
	switch {
	case trialStart.MatchString(q):
		m := trialStart.FindStringSubmatch(q)
		if prior.label != m[3] {
			x = expenseTrial{label: m[3]}
		}
		amount = m[4]
		if m[2] != "" {
			x.day = s.availableDay(m[2])
		}
		switch {
		case m[1] != "" && m[5] != "":
			x.end = ""
		case m[1]+m[5] != "":
			x.end = s.availableDay(m[1] + m[5])
		case prior.label == x.label:
			x.end = prior.end
		case balance.selected != "":
			x.end = balance.selected
		case len(balance.ends) == 1:
			x.end = balance.ends[0]
		case len(balance.ends) == 0:
			x.end = s.End
		default:
			for _, end := range balance.ends {
				r.DraftChoices = append(r.DraftChoices, end+"まで")
			}
		}
	case prior.label == "":
		return Reply{}, expenseTrial{}, false, nil
	case trialAmount.MatchString(q):
		amount = trialAmount.FindStringSubmatch(q)[1]
	case trialDay.MatchString(q):
		x.day = s.availableDay(trialDay.FindStringSubmatch(q)[1])
	case trialEnd.MatchString(q):
		x.end = s.availableDay(trialEnd.FindStringSubmatch(q)[1])
	default:
		return Reply{}, expenseTrial{}, false, nil
	}
	if amount != "" {
		x.amount = cardAmount(strings.TrimSuffix(amount, "万"))
		if strings.HasSuffix(amount, "万") {
			x.amount *= 10000
		}
		if x.amount <= 0 || x.amount > 999999999 {
			r.Text = "支出額は1円から999999999円までの範囲で入力してください。"
			x.amount = 0
			return r, x, true, nil
		}
	}
	switch {
	case x.amount == 0:
		r.Text = "支出額を円で指定してください。"
	case x.end == "":
		r.Text = "いつまでの残高を調べますか？ 見通しの範囲（" + sourcePeriod(s.since(), s.End) + "）で「○月○日まで」と指定してください。"
	case x.day == "" || x.day > x.end:
		r.Text = fmt.Sprintf("%s%d円の支払日を%sの範囲で指定してください。カード払いの場合は引落日を使います。", x.label, x.amount, sourcePeriod(s.since(), x.end))
	default:
		result, err := s.compareExpense(x)
		return result, x, true, err
	}
	return r, x, true, nil
}

func (s Snapshot) compareExpense(x expenseTrial) (Reply, error) {
	if x.day < s.since() || x.day > x.end || x.end > s.End || x.amount <= 0 || x.amount > 999999999 {
		return Reply{}, ErrChange
	}
	events, err := s.base()
	if err != nil {
		return Reply{}, err
	}
	w := s
	w.End = x.end
	before, err := w.scenario(events, nil, nil)
	if err != nil {
		return Reply{}, err
	}
	debit := -x.amount
	after, err := w.scenario(append(events, forecast.Event{ID: "trial/expense", Date: x.day, Yen: &debit}), nil, nil)
	if err != nil {
		return Reply{}, err
	}
	a, b := before.Forecast.Days, after.Forecast.Days
	current, proposed := summarizeFunding(before.Forecast, ""), summarizeFunding(after.Forecast, "")
	msg := fmt.Sprintf("%sに%s%d円を予算外で支払うと、%sの日末残高は%d円から%d円になります（補填前）。期限までに必要な追加手取りは%d円から%d円になります。", x.day, x.label, x.amount, x.end, a[len(a)-1].Closing, b[len(b)-1].Closing, current.Total, proposed.Total)
	if d := firstFundingIncrease(current, proposed); d != nil {
		msg += fmt.Sprintf("最初に差が出るのは%sで、その日までにさらに%d円必要です。", d.Date, d.Extra)
	}
	if n, _ := w.unknownCounts(); n > 0 {
		msg += fmt.Sprintf("未確認の入出金%d件を除いた暫定値です。", n)
	}
	if len(before.Undated) > 0 || len(s.budgetGapsThrough(x.end)) > 0 {
		msg += "未配分または未設定の予算があるため、必要額は暫定です。"
	}
	msg += "この支出は保存していません。"
	return Reply{Version: s.Version, LocalPreview: true, Text: msg, Sources: []Source{source("一度だけの支出", sourcePeriod(s.since(), x.end), "現行の予算と見込み入金を含め、指定した支払日に一度だけ出金を加えました。")}}, nil
}
