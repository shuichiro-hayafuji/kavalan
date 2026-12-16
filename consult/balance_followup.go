package consult

import (
	"regexp"
	"slices"
	"strings"
)

// 照会が複数あっても、同じ期限までに除外した入出金は一組だけ。
type balanceContext struct {
	ends     []string
	choosing bool
}

func (c *balanceContext) record(end string) {
	if end != "" && !slices.Contains(c.ends, end) {
		c.ends = append(c.ends, end)
	}
}

var balanceDateChoice = regexp.MustCompile(`^(` + availabilityDate + `)(までの未確認の内訳(?:は)?|まで)?$`)

func balanceChoice(end string) string { return end + "までの未確認の内訳" }

func (c balanceContext) choices() []string {
	var out []string
	for _, end := range c.ends {
		out = append(out, balanceChoice(end))
	}
	return out
}

func (s Snapshot) balanceEvidence(end string) *Query {
	return &Query{Kind: "room_unknown", Start: s.since(), End: end}
}

func (c balanceContext) follow(s Snapshot, raw string) (Reply, bool) {
	if len(c.ends) == 0 {
		return Reply{}, false
	}
	r := Reply{Version: s.Version, LocalPreview: true, balance: c}
	end := ""
	switch raw {
	case "未確認の内訳", "未確認の内訳は", "未確認の内訳を教えて", "未確認の内訳を見せて", "未確認の入出金は", "未確認分の内訳は", "未確認の内訳を見る":
		if len(c.ends) > 1 {
			r.balance.choosing = true
			r.Text = "どの時点までの未確認分を調べますか？ 日付未定の入出金はどの時点にも含みます。"
			r.DraftChoices = c.choices()
			return r, true
		}
		end = c.ends[0]
	default:
		match := balanceDateChoice.FindStringSubmatch(narrowNumbers(raw))
		if match == nil || !c.choosing && !strings.Contains(match[2], "未確認") {
			return Reply{}, false
		}
		end = s.availableDay(match[1])
		if !slices.Contains(c.ends, end) {
			r.balance.choosing = true
			r.Text = "直前の残高照会に該当する日がありません。確認したい期限を選んでください。"
			r.DraftChoices = c.choices()
			return r, true
		}
	}
	r.balance.choosing = false
	count, u := s.unknownCountsThrough(end)
	scope := sourcePeriod(s.since(), end)
	r.Text = scope + "の残高から除いた未確認の入出金はありません。"
	if count > 0 {
		var b strings.Builder
		BalanceDates{Unknown: count, UnknownBreakdown: u}.writeWarnings(&b)
		detail := strings.TrimSpace(b.String())
		r.Text = scope + "\n" + detail + "\n「照会と試算」から個別の内訳を確認できます。"
		r.Sources = []Source{{Title: "未確認の入出金", Scope: scope, Detail: detail, FactQuery: s.balanceEvidence(end)}}
	}
	for _, d := range c.ends {
		if d != end {
			r.DraftChoices = append(r.DraftChoices, balanceChoice(d))
		}
	}
	return r, true
}
