package consult

import "fmt"

const (
	adjustOffset  = "最新の不足額に合わせて減額を見直す"
	restoreOffset = "元の減額に戻して試算する"
)

// 同じ家計版で、直前に再試算した日割り予算案と調整先に限って切り替える。
type offsetReview struct {
	keep, category string
	previous       int64
	basis          dailyBasis
	original       []Difference
	latest         int64
	adjusted       bool
}

func (s Snapshot) reviewOffset(old *offsetReview, adjust bool) (Reply, *offsetReview, error) {
	if old == nil || old.adjusted == adjust {
		return Reply{}, nil, ErrStep
	}
	latest, offset, keep, e := s.latestOffset(old.basis, old.original)
	if e != nil {
		return Reply{}, nil, e
	}
	if offset == nil || offset.Reduction != old.latest || keep != old.keep {
		return Reply{}, nil, ErrStale
	}
	review := *old
	// 元の減額を表示する際に、再調整案の内訳を書き換えない。
	var daily *DailyConversion
	if latest.Result.Daily != nil {
		d, o := *latest.Result.Daily, *offset
		o.Reduction = old.previous
		d.Offset = &o
		daily = &d
	}
	original, e := s.previousProposal(old.original, daily)
	if e != nil {
		return Reply{}, nil, e
	}
	review.adjusted = adjust
	selected := original
	label := "元の減額に戻した案です。"
	if adjust {
		selected = latest
		label = "最新の不足額に合わせた案です。"
	}
	a, b := original.Result.Impact.Proposed, latest.Result.Impact.Proposed
	r := Reply{Version: s.Version, Rechecked: true, LocalPreview: true}
	r.Text = fmt.Sprintf("%s%s\n%sの減額と全期間の追加手取りを比較しました。\n元の案　減額%d円、追加手取り%d円\n再調整案　減額%d円、追加手取り%d円", label, review.keep, review.category, review.previous, a.Total, review.latest, b.Total)
	if offset.BeforePayment > 0 {
		r.Text += fmt.Sprintf("\n%sの支払いより前の不足%d円は、この減額では補えません。", offset.Payment, offset.BeforePayment)
	}
	if len(selected.Result.Differences) == 0 {
		r.Text += "\n現在の予算と同じため、変更は不要です。"
	} else {
		r.Proposals = []Proposal{selected}
		r.Text += "\n予算はまだ変更していません。"
	}
	r.Sources = []Source{source("最新の家計で減額を比較", sourcePeriod(s.since(), s.End), "登録済みの見込み入金を含みます。仮の副業入金やカード振替は含めません。")}
	return r, &review, nil
}

// 家計の更新で変わらなかった予算と利用済み額から、元の指定単位を復元する。
func (s Snapshot) latestOffset(basis dailyBasis, rows []Difference) (Proposal, *BudgetOffset, string, error) {
	for _, b := range s.Budgets {
		if b.ID != basis.budgetID || b.Mode != "daily" {
			continue
		}
		limit := b.Limit
		for _, d := range rows {
			if d.ID == b.ID {
				limit = d.After
			}
		}
		if basis.period == nil {
			p, e := s.dailyPreview(DailyPreview{Version: s.Version, BudgetID: b.ID, Yen: &basis.yen, OffsetBudgetID: basis.offsetID})
			if e != nil {
				return Proposal{}, nil, "", e
			}
			d := p.Result.Daily
			if d.Limit != limit {
				return Proposal{}, nil, "", ErrChange
			}
			return p, d.Offset, fmt.Sprintf("%sは1日%d円のままです。", b.Category, d.Yen), nil
		}
		p := Proposal{Input: Preview{Version: s.Version, Changes: []Change{{ID: b.ID, Limit: &limit}}}}
		c, e := s.Compare(p.Input.Changes)
		if e != nil {
			return Proposal{}, nil, "", e
		}
		p.Result = c
		p, o, e := s.offsetBudget(p, b, basis.offsetID)
		if e != nil {
			return Proposal{}, nil, "", e
		}
		keep := fmt.Sprintf("%sは期間総額%d円（残り%d円）のままです。", b.Category, limit, limit-b.Spent)
		if basis.period.kind == remainingLimit {
			keep = fmt.Sprintf("%sは残り%d円（期間総額%d円）のままです。", b.Category, limit-b.Spent, limit)
		}
		return p, o, keep, nil
	}
	return Proposal{}, nil, "", ErrChange
}
