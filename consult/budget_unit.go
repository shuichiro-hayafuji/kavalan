package consult

import (
	"fmt"
	"regexp"
	"strings"
)

// 金額だけの追質問を、同じ版の一つの日割り予算に結び付ける。
type budgetUnit struct {
	id, offset string
	daily      bool
}

var budgetUnitAmount = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 　]*(?:(日額|毎日|1日(?:あたり)?|総額|期間総額|予算総額)(?:を|は|で)?)? *(\d+|\d{1,3}(?:,\d{3})+)円?(?:なら|だと|にしたら|にして|に変更|で試算して)?$`)

func (s Snapshot) unitOf(r Reply) *budgetUnit {
	if len(r.Proposals) != 1 || len(r.Funding)+len(r.Rooms)+len(r.Advice) > 0 || r.pendingFunding != nil || r.allocation != nil || r.Rechecked {
		return nil
	}
	p := r.Proposals[0]
	if d := p.Result.Daily; d != nil {
		u := &budgetUnit{id: d.BudgetID, daily: true}
		if d.Offset != nil {
			u.offset = d.Offset.BudgetID
		}
		return u
	}
	if len(p.Input.Changes) != 1 {
		return nil
	}
	for _, d := range p.Result.Differences {
		if d.New != nil || d.Hold != nil {
			return nil
		}
	}
	for _, b := range s.Budgets {
		if b.ID == p.Input.Changes[0].ID && b.Mode == "daily" && b.End <= s.End && b.End >= s.since() {
			return &budgetUnit{id: b.ID}
		}
	}
	return nil
}

func (s Snapshot) reviseUnit(last *budgetUnit, raw string) (Reply, *budgetUnit, error) {
	if last == nil {
		return Reply{}, nil, nil
	}
	m := budgetUnitAmount.FindStringSubmatch(strings.TrimSpace(narrowNumbers(raw)))
	if m == nil {
		return Reply{}, nil, nil
	}
	u := *last
	switch m[1] {
	case "":
	case "総額", "期間総額", "予算総額":
		u.daily = false
	default:
		u.daily = true
	}
	n := cardAmount(m[2])
	r := Reply{LocalPreview: true, Version: s.Version}
	if n > 9999999 {
		r.Text = "金額は7桁以内で入力してください。"
		return r, last, nil
	}
	for _, b := range s.Budgets {
		if b.ID != u.id || b.Mode != "daily" {
			continue
		}
		start := max(b.Start, s.since())
		period := sourcePeriod(b.Start, b.End)
		var p Proposal
		var o *BudgetOffset
		var e error
		if u.daily {
			p, e = s.dailyPreview(DailyPreview{s.Version, b.ID, &n, u.offset})
			if e != nil {
				return Reply{}, nil, e
			}
			d := p.Result.Daily
			o = d.Offset
			r.Text = fmt.Sprintf("%sの%sは日額%d円で試算しました。利用済み%d円に、%sからの%d日分を加えた期間総額は%d円です。", period, b.Category, n, d.Spent, start, d.Days, d.Limit)
		} else {
			if n < b.Spent {
				r.Text = fmt.Sprintf("%sの%sはすでに%d円使っています。期間総額は利用済み額以上で指定してください。", period, b.Category, b.Spent)
				return r, &u, nil
			}
			p.Input = Preview{Version: s.Version, Changes: []Change{{ID: b.ID, Limit: &n}}}
			p.Result, e = s.Compare(p.Input.Changes)
			if e != nil {
				return Reply{}, nil, e
			}
			if u.offset != "" {
				p, o, e = s.offsetBudget(p, b, u.offset)
				if e != nil {
					return Reply{}, nil, e
				}
			}
			r.Text = fmt.Sprintf("%sの%sは期間総額%d円で試算しました。利用済み%d円を引いた残り%d円を%sから日割りにします。", period, b.Category, n, b.Spent, n-b.Spent, start)
		}
		if o != nil {
			if o.Reduction == 0 {
				r.Text += o.Category + "は変更しません。"
			} else {
				r.Text += fmt.Sprintf("%sの未使用分から%d円減らす案です。", o.Category, o.Reduction)
			}
			if o.BeforePayment > 0 {
				r.Text += fmt.Sprintf("支払日前の不足%d円はこの減額では補えません。", o.BeforePayment)
			}
		}
		r.Sources = []Source{source("直前の予算案を再計算", b.Category+" ・ "+period, r.Text)}
		if len(p.Result.Differences) == 0 {
			r.Text += "現在の予算と同額です。"
		} else {
			r.Proposals = []Proposal{p}
			if need := p.Result.Impact.Proposed.Total; need > 0 {
				r.Text += fmt.Sprintf("見通し全体で追加の手取りが%d円必要です。", need)
			} else {
				r.Text += "日末の不足を補う追加収入は不要です。"
			}
			r.Text += "予算はまだ変更していません。"
		}
		return r, &u, nil
	}
	return Reply{}, nil, ErrStale
}
