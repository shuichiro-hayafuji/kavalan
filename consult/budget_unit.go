package consult

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// 金額だけの追質問を、同じ版の一つの日割り予算に結び付ける。
type unitKind uint8

const (
	periodLimit unitKind = iota
	dailyRate
	remainingLimit
)

type budgetUnit struct {
	id, offset string
	kind       unitKind
}

var budgetUnitAmount = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 　]*(?:(日額|毎日|1日(?:あたり)?|総額|期間総額|予算総額|残り|残額|残り予算)(?:を|は|で)?)? *(\d+|\d{1,3}(?:,\d{3})+)円?(?:なら|だと|にしたら|にして|に変更|で試算して)?$`)

func (s Snapshot) unitOf(r Reply) *budgetUnit {
	if r.periodUnit != nil {
		return r.periodUnit
	}
	if len(r.Proposals) != 1 || len(r.Funding)+len(r.Rooms)+len(r.Advice) > 0 || r.pendingFunding != nil || r.allocation != nil || r.Rechecked {
		return nil
	}
	p := r.Proposals[0]
	if d := p.Result.Daily; d != nil {
		u := &budgetUnit{id: d.BudgetID, kind: dailyRate}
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
		u.kind = periodLimit
	case "残り", "残額", "残り予算":
		u.kind = remainingLimit
	default:
		u.kind = dailyRate
	}
	n := cardAmount(m[2])
	r := Reply{LocalPreview: true, Version: s.Version}
	if n > 9999999 {
		r.Text = "金額は7桁以内で入力してください。"
		return r, last, nil
	}
	return s.calculateUnit(u, n, "直前の予算案を再計算")
}

func (s Snapshot) calculateUnit(u budgetUnit, n int64, title string) (Reply, *budgetUnit, error) {
	r := Reply{LocalPreview: true, Version: s.Version}
	for _, b := range s.Budgets {
		if b.ID != u.id || b.Mode != "daily" {
			continue
		}
		start := max(b.Start, s.since())
		period := sourcePeriod(b.Start, b.End)
		var p Proposal
		var o *BudgetOffset
		var e error
		if u.kind == dailyRate {
			p, e = s.dailyPreview(DailyPreview{s.Version, b.ID, &n, u.offset})
			if e != nil {
				return Reply{}, nil, e
			}
			d := p.Result.Daily
			o = d.Offset
			r.Text = fmt.Sprintf("%sの%sは日額%d円で試算しました。利用済み%d円に、%sからの%d日分を加えた期間総額は%d円です。", period, b.Category, n, d.Spent, start, d.Days, d.Limit)
		} else {
			if u.kind == remainingLimit {
				n, e = domain.Budget(b).RemainingLimit(n)
				if e != nil {
					return Reply{}, nil, e
				}
			}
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
			if u.kind == remainingLimit {
				r.Text = fmt.Sprintf("%sの%sは残り%d円で試算しました。利用済み%d円を加えた期間総額は%d円です。", period, b.Category, n-b.Spent, b.Spent, n)
			} else {
				r.Text = fmt.Sprintf("%sの%sは期間総額%d円で試算しました。利用済み%d円を引いた残りは%d円です。", period, b.Category, n, b.Spent, n-b.Spent)
			}
			split, err := dailyBreakdown(start, b.End, n-b.Spent)
			if err != nil {
				return Reply{}, nil, err
			}
			r.Text += split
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
		r.Sources = []Source{source(title, b.Category+" ・ "+period, r.Text)}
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

// 資金繰りと同じ日割り結果から、日額が等しい連続日をまとめる。
func dailyBreakdown(start, end string, remaining int64) (string, error) {
	from, to, e := dates(start, end)
	if e != nil {
		return "", e
	}
	var parts []string
	var first, last string
	var rate int64
	flush := func() {
		if first == last {
			parts = append(parts, fmt.Sprintf("%sは%d円", first, rate))
		} else {
			parts = append(parts, fmt.Sprintf("%sは1日%d円", sourcePeriod(first, last), rate))
		}
	}
	distributeDaily(from, to, remaining, func(date string, n int64) {
		if first == "" || rate != n {
			if first != "" {
				flush()
			}
			first, rate = date, n
		}
		last = date
	})
	flush()
	return strings.Join(parts, "、") + "です。", nil
}
