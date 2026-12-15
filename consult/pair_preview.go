package consult

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 比較直後の一つの費目に限定する。モデルの回答文から金額を拾わない。
type pairContext struct {
	category, month string
	amount          int64
	hasAmount       bool
}

var pairFollow = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 ]*(今月|来月|翌月)?(?:だけ|のみ)?(?:の予算)?(?:を|は|で|も)? *(その金額|同じ金額|(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:万)?円?)? *(?:に|で|なら|にしたら|にして|に変更|に変更して|にすると|変更して|を変更して|で試算して|で試算|を試算|を試算して|にしたい|にしてみて|でお願い|はどう)?[。?？]?$`)

func (p pairContext) parse(question string) (pairContext, bool) {
	if p.category == "" || len(question) > 512 {
		return pairContext{}, false
	}
	q := narrowNumbers(question)
	for _, month := range []string{"今月", "来月", "翌月"} {
		q = strings.Replace(q, month+"の"+p.category, month, 1)
	}
	m := pairFollow.FindStringSubmatch(q)
	if m == nil || m[1] == "" && m[2] == "" {
		return pairContext{}, false
	}
	if m[1] != "" {
		if p.month != "" && m[2] == "" {
			p.hasAmount = false
			p.amount = 0
		}
		p.month = m[1]
		if p.month == "来月" {
			p.month = "翌月"
		}
	}
	if m[2] != "" && m[2] != "その金額" && m[2] != "同じ金額" {
		raw := strings.TrimSuffix(strings.ReplaceAll(m[2], ",", ""), "円")
		n, e := strconv.ParseInt(strings.TrimSuffix(raw, "万"), 10, 64)
		p.hasAmount = e == nil && n <= 9999999
		if strings.HasSuffix(raw, "万") {
			p.hasAmount = p.hasAmount && n <= 999
			if p.hasAmount {
				n *= 10000
			}
		}
		if p.hasAmount {
			p.amount = n
		} else {
			p.amount = 0
		}
	}
	return p, true
}

func (s Snapshot) pairPreview(p pairContext) (Reply, pairContext, error) {
	r := Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}
	if p.month == "" {
		r.PairPrompt = "month"
		if p.hasAmount {
			r.Text = fmt.Sprintf("%sの予算を%d円にするのは、今月と翌月のどちらですか？", p.category, p.amount)
		} else {
			r.Text = p.category + "の予算は今月と翌月のどちらを変更しますか？ 変更後の総額も教えてください。"
		}
		return r, p, nil
	}
	q := Query{"budget_pair", s.since(), s.since(), p.category}
	result, err := s.Select(q)
	if err != nil {
		return Reply{}, pairContext{}, err
	}
	pair := result.BudgetPair
	target := pair.Current
	if p.month == "翌月" {
		target = pair.Next
	}
	if target == nil {
		r.Text = pair.Missing
		return r, pairContext{}, nil
	}
	label := p.month + "（" + sourcePeriod(target.Start, target.End) + "）の" + p.category
	r.Sources = append(r.Sources, source("変更対象の予算", label, fmt.Sprintf("現行%d円、記録済みの実績%d円。他の予算と入出金は維持。", target.Limit, target.Spent)))
	switch {
	case !p.hasAmount:
		r.Text = fmt.Sprintf("%sは現在%d円です。変更後の予算総額を円で教えてください。", label, target.Limit)
	case p.amount < target.Spent:
		r.Text = fmt.Sprintf("%sの記録済み実績は%d円です。実績以上の金額を指定してください。", label, target.Spent)
	case p.amount == target.Limit:
		r.Text = label + "はすでにその予算額です。別の金額を試せます。"
	default:
		var id string
		for _, b := range s.Budgets {
			if b.Category == p.category && b.Start == target.Start && b.End == target.End {
				id = b.ID
				break
			}
		}
		limit := p.amount
		input := Preview{Version: s.Version, Changes: []Change{{ID: id, Limit: &limit}}}
		c, e := s.Compare(input.Changes)
		if e != nil {
			return Reply{}, pairContext{}, e
		}
		r.Proposals = []Proposal{{Input: input, Result: c}}
		r.Sources = append(r.Sources, source("予算変更の試算", sourcePeriod(s.since(), s.End), "他の予算と入出金を維持して残高と必要な手取りを再計算。"))
		r.Text = fmt.Sprintf("%sだけを%d円から%d円に変更した場合の試算です。まだ反映していません。", label, target.Limit, p.amount)
		for _, payment := range c.Impact.Payments {
			if payment.Outside {
				r.Text += "支払日が予測期間外のため、該当する出金は含みません。"
			}
		}
		return r, p, nil
	}
	p.amount = 0
	p.hasAmount = false
	return r, p, nil
}
