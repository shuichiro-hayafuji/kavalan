package consult

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// 金額だけの訂正では支払日と照会期限を維持する。前の試算結果は加算しない。
type expenseTrial struct {
	held            bool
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
	if q == keepExpense || q == separateExpense {
		return s.resolveExpense(q, prior)
	}
	x := prior
	x.held = false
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
		case balance.Selected != "":
			x.end = balance.Selected
		case len(balance.Ends) == 1:
			x.end = balance.Ends[0]
		case len(balance.Ends) == 0:
			x.end = s.End
		default:
			for _, end := range balance.Ends {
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
		if s.expenseOverlap(x) {
			r.holdExpense(x)
			return r, r.expense, true, nil
		}
		summary, err := s.compareExpense(x)
		if err != nil {
			return Reply{}, x, true, err
		}
		r.Sources = []Source{s.expenseSource(x)}
		s.describeExpenses(&r, x, []expenseSummary{summary})
		return r, x, true, nil
	}
	return r, x, true, nil
}

// モデルには比較の集計だけを返す。費目や元の明細、日別推移は渡さない。
type expenseSummary struct {
	current, proposed                 FundingPlan
	amount                            int64
	CurrentClosing, ProposedClosing   int64
	CurrentRequired, ProposedRequired int64
	FirstIncrease                     *FundingIncrease
	UnknownFacts, UndatedBudgets      int
}

func (x expenseTrial) valid(s Snapshot) bool {
	_, _, err := dates(x.day, x.end)
	return err == nil && x.day >= s.since() && x.end <= s.End && x.amount > 0 && x.amount <= 999999999
}

func (s Snapshot) compareExpense(x expenseTrial) (expenseSummary, error) {
	if !x.valid(s) {
		return expenseSummary{}, ErrChange
	}
	events, err := s.base()
	if err != nil {
		return expenseSummary{}, err
	}
	w := s
	w.End = x.end
	before, err := w.scenario(events, nil, nil)
	if err != nil {
		return expenseSummary{}, err
	}
	debit := -x.amount
	after, err := w.scenario(append(events, forecast.Event{ID: "trial/expense", Date: x.day, Yen: &debit}), nil, nil)
	if err != nil {
		return expenseSummary{}, err
	}
	a, b := before.Forecast.Days, after.Forecast.Days
	current, proposed, increase := application.CompareFunding(before.Forecast, after.Forecast, "")
	unknown, _ := w.unknownCounts()
	summary := expenseSummary{
		current: current, proposed: proposed,
		amount:         x.amount,
		CurrentClosing: a[len(a)-1].Closing, ProposedClosing: b[len(b)-1].Closing,
		CurrentRequired: current.Total, ProposedRequired: proposed.Total,
		FirstIncrease: increase, UnknownFacts: unknown, UndatedBudgets: len(before.Undated),
	}
	return summary, nil
}

func (s Snapshot) expenseSource(x expenseTrial) Source {
	return source("一度だけの支出", sourcePeriod(s.since(), x.end), fmt.Sprintf("現行の予算と見込み入金を含め、%sの出金に%d円を一度だけ加えました。", x.day, x.amount))
}

// ExpensePlan は本人の画面用。追加支出がゼロの行は各案に共通の現行予算。
type ExpensePlan struct {
	Draft  *TrialDraft `json:",omitempty"`
	Amount int64
	Plan   FundingPlan
}

func (s Snapshot) describeExpenses(r *Reply, x expenseTrial, results []expenseSummary) {
	first := results[0]
	r.ExpensePlans = []ExpensePlan{{Plan: first.current}}
	for _, v := range results {
		draft := s.trialDraft(x.label, x.day, -v.amount, "予算相談で試算した一度だけの支出")
		r.ExpensePlans = append(r.ExpensePlans, ExpensePlan{Amount: v.amount, Plan: v.proposed, Draft: draft})
	}
	var msg string
	if len(results) == 1 {
		msg = fmt.Sprintf("%sに%s%d円を予算外で支払うと、%sの日末残高は%d円から%d円になります（補填前）。期限までに必要な追加手取りは%d円から%d円になります。", x.day, x.label, x.amount, x.end, first.CurrentClosing, first.ProposedClosing, first.CurrentRequired, first.ProposedRequired)
	} else {
		msg = fmt.Sprintf("%sに支払う場合の比較（%sまで）\n補填前の日末残高と必要な追加手取り\n現行　残高%d円、手取り%d円", x.day, x.end, first.CurrentClosing, first.CurrentRequired)
		for _, v := range results {
			msg += fmt.Sprintf("\n%d円の支出　残高%d円、手取り%d円", v.amount, v.ProposedClosing, v.ProposedRequired)
		}
		msg += "\n"
	}
	for _, v := range results {
		if d := v.FirstIncrease; d != nil {
			if len(results) == 1 {
				msg += fmt.Sprintf("最初に差が出るのは%sで、その日までにさらに%d円必要です。", d.Date, d.Extra)
			} else {
				msg += fmt.Sprintf("%d円の案は%sまでに現行より%d円多く必要です。\n", v.amount, d.Date, d.Extra)
			}
		}
	}
	if n := first.UnknownFacts; n > 0 {
		msg += fmt.Sprintf("未確認の入出金%d件を除いた暫定値です。", n)
	}
	if first.UndatedBudgets > 0 || len(s.budgetGapsThrough(x.end)) > 0 {
		msg += "未配分または未設定の予算があるため、必要額は暫定です。"
	}
	r.Text = msg + "この支出は保存していません。"
}
