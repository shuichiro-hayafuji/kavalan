package consult

import (
	"regexp"

	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
)

// 照会が複数あっても、同じ期限までに除外した入出金は一組だけ。
type balanceContext domain.Deadlines

func (c *balanceContext) record(end string) { (*domain.Deadlines)(c).Record(end) }

var balanceDateChoice = regexp.MustCompile(`^(` + availabilityDate + `)(までの未確認の内訳(?:は)?|までの` + expenseNeed + `|まで)?$`)

func balanceChoice(end string) string { return end + "までの未確認の内訳" }

func (c balanceContext) choices() []string {
	var out []string
	for _, end := range c.Ends {
		if c.Expenses {
			out = append(out, end+"まで")
		} else {
			out = append(out, balanceChoice(end))
		}
	}
	return out
}

func (s Snapshot) balanceEvidence(end string) *Query {
	return &Query{Kind: "room_unknown", Start: s.since(), End: end}
}

func (c balanceContext) follow(s Snapshot, raw string) (Reply, bool) {
	// 訂正後は新しい相談になる。明示した期限だけを使い、前の家計版の結果は引き継がない。
	if len(c.Ends) == 0 {
		match := balanceDateChoice.FindStringSubmatch(narrowNumbers(raw))
		if match == nil || !strings.HasPrefix(match[2], "までの") {
			return Reply{}, false
		}
		end := s.availableDay(match[1])
		if end == "" {
			return Reply{Version: s.Version, LocalPreview: true, Text: "期限を特定できません。現在の見通し（" + sourcePeriod(s.since(), s.End) + "）の中から年月日を指定してください。"}, true
		}
		c.record(end)
		raw = strings.TrimPrefix(match[2], "までの")
	}
	r := Reply{Version: s.Version, LocalPreview: true, balance: c}
	d := (*domain.Deadlines)(&r.balance)
	expenses := false
	switch raw {
	case expenseNeed, "未確認の出金を含めると", "未確認の支出も含めると", "未確認の出金を含めるといくら必要":
		expenses = true
		if !d.Resolve(true) {
			r.Text = "いつまでの支払いを含めて試算しますか？"
			r.DraftChoices = r.balance.choices()
			return r, true
		}
	case "未確認の内訳", "未確認の内訳は", "未確認の内訳を教えて", "未確認の内訳を見せて", "未確認の入出金は", "未確認分の内訳は", "未確認の内訳を見る":
		if !d.Resolve(false) {
			r.Text = "どの時点までの未確認分を調べますか？ 日付未定の入出金はどの時点にも含みます。"
			r.DraftChoices = r.balance.choices()
			return r, true
		}
	default:
		match := balanceDateChoice.FindStringSubmatch(narrowNumbers(raw))
		if match == nil || !c.Choosing && !strings.Contains(match[2], "未確認") {
			return Reply{}, false
		}
		switch match[2] {
		case "までの" + expenseNeed:
			expenses = true
		case "", "まで":
			expenses = c.Choosing && c.Expenses
		}
		if !d.Choose(s.availableDay(match[1])) {
			r.Text = "直前の残高照会に該当する日がありません。確認したい期限を選んでください。"
			r.DraftChoices = r.balance.choices()
			return r, true
		}
	}
	end := d.Selected
	if expenses {
		r.ReaskQuestion = end + "までの" + expenseNeed + "？"
		s.compareBalanceExpenses(&r, end)
		return r, true
	}
	r.ReaskQuestion = balanceChoice(end) + "は？"
	count, u := s.unknownCountsThrough(end)
	scope := sourcePeriod(s.since(), end)
	r.Text = scope + "の残高から除いた未確認の入出金はありません。"
	if count > 0 {
		var b strings.Builder
		var dates BalanceDates
		dates.Unknown, dates.UnknownBreakdown = count, u
		dates.writeWarnings(&b)
		detail := strings.TrimSpace(b.String())
		r.Text = scope + "\n" + detail + "\n「照会と試算」から個別の内訳を確認できます。"
		r.Sources = []Source{{Title: "未確認の入出金", Scope: scope, Detail: detail, FactQuery: s.balanceEvidence(end)}}
	}
	if u.Debit > 0 {
		r.DraftChoices = append(r.DraftChoices, expenseNeed+"？")
	}
	for _, d := range c.Ends {
		if d != end {
			r.DraftChoices = append(r.DraftChoices, balanceChoice(d))
		}
	}
	return r, true
}
