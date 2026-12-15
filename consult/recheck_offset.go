package consult

import "fmt"

const (
	adjustOffset  = "最新の不足額に合わせて減額を見直す"
	restoreOffset = "元の減額に戻して試算する"
)

// 同じ家計版で、直前に再試算した日額案と調整先に限って切り替える。
type offsetReview struct {
	basis    dailyBasis
	original []Difference
	latest   int64
	adjusted bool
}

func (s Snapshot) reviewOffset(old *offsetReview, adjust bool) (Reply, *offsetReview, error) {
	if old == nil || old.adjusted == adjust {
		return Reply{}, nil, ErrStep
	}
	daily, review, e := s.recheckDaily(&old.basis, old.original)
	if e != nil {
		return Reply{}, nil, e
	}
	if review == nil || review.latest != old.latest {
		return Reply{}, nil, ErrStale
	}
	original, e := s.previousProposal(old.original, daily)
	if e != nil {
		return Reply{}, nil, e
	}
	latest, e := s.dailyPreview(DailyPreview{Version: s.Version, BudgetID: old.basis.budgetID, Yen: &old.basis.yen, OffsetBudgetID: old.basis.offsetID})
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
	r.Text = fmt.Sprintf("%s%sは1日%d円のままです。\n%sの減額と全期間の追加手取りを比較しました。\n元の案　減額%d円、追加手取り%d円\n再調整案　減額%d円、追加手取り%d円", label, daily.Category, daily.Yen, daily.Offset.Category, daily.Offset.Reduction, a.Total, review.latest, b.Total)
	if daily.Offset.BeforePayment > 0 {
		r.Text += fmt.Sprintf("\n%sの支払いより前の不足%d円は、この減額では補えません。", daily.Offset.Payment, daily.Offset.BeforePayment)
	}
	if len(selected.Result.Differences) == 0 {
		r.Text += "\n現在の予算と同じため、変更は不要です。"
	} else {
		r.Proposals = []Proposal{selected}
		r.Text += "\n予算はまだ変更していません。"
	}
	r.Sources = []Source{source("最新の家計で減額を比較", sourcePeriod(s.since(), s.End), "登録済みの見込み入金を含みます。仮の副業入金やカード振替は含めません。")}
	return r, review, nil
}
