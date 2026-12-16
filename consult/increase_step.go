package consult

import (
	"fmt"
	"slices"
)

// 同じ質問の増額照会で返した支払日だけを選択できる。重複保留の解除は本人の操作に限る。
type increaseRequest struct {
	Version, Through, AvailableFrom string
	TrialNet                        *int64
}

type increaseTotals struct {
	Total, BeforeAvailable                     int64
	First, FirstAfterAvailable, FirstDebitRisk *Deadline
}

func totalsForIncrease(p FundingPlan, available string) increaseTotals {
	t := increaseTotals{Total: p.Total, BeforeAvailable: p.BeforeAvailable}
	if len(p.Deadlines) > 0 {
		t.First = &p.Deadlines[0]
	}
	if available != "" {
		for i := range p.Deadlines {
			if p.Deadlines[i].Date >= available {
				t.FirstAfterAvailable = &p.Deadlines[i]
				break
			}
		}
	}
	if len(p.DebitRisks) > 0 {
		t.FirstDebitRisk = &p.DebitRisks[0]
	}
	return t
}

// 明細、費目名、個々の残高、入力候補は追加照会に渡さない。
type increaseSummary struct {
	Through, AvailableFrom                      string
	TrialNet                                    *int64
	Current, WithoutEstimated                   increaseTotals
	ExcludedCount, UnknownFacts, UndatedBudgets int
	Pending                                     bool
}

func (s Snapshot) increaseStep(report *IncreaseReport, q increaseRequest) (Reply, increaseSummary, error) {
	var offered Reply
	var summary increaseSummary
	if q.Version != s.Version {
		return Reply{}, summary, ErrStale
	}
	offered.offerIncreaseFunding(report)
	d := offered.increaseDays
	if d == nil || !slices.Contains(d.dates, q.Through) {
		return Reply{}, summary, ErrStep
	}
	if q.AvailableFrom != "" && (len(q.AvailableFrom) != 10 || s.availableDay(q.AvailableFrom) != q.AvailableFrom) {
		return Reply{}, summary, ErrStep
	}
	if q.TrialNet != nil && (q.AvailableFrom == "" || *q.TrialNet < 1 || *q.TrialNet > 999999999) {
		return Reply{}, summary, ErrStep
	}
	d.available, d.trial = q.AvailableFrom, q.TrialNet
	r, ok, e := s.increaseFunding(d, increaseDateOption(q.Through))
	if e != nil {
		return Reply{}, summary, e
	}
	if !ok || len(r.Funding) != 1 {
		return Reply{}, summary, ErrStep
	}
	r.LocalPreview = false
	f := r.Funding[0]
	detail := fmt.Sprintf("引落までの追加手取りは%d円。", f.Current.Total)
	if f.AvailableFrom != "" {
		detail += fmt.Sprintf("最短入金日は%s。前日までに別途%d円が必要です。", f.AvailableFrom, f.Current.BeforeAvailable)
	}
	if f.TrialNet != nil {
		detail += fmt.Sprintf("副業の手取り%d円を一度受け取ると仮定。", *f.TrialNet)
	} else if f.HeldTrial != nil {
		detail += fmt.Sprintf("同日同額の入金があるため、副業の手取り%d円は保留。", *f.HeldTrial)
	}
	if f.ExcludedCount > 0 {
		detail += fmt.Sprintf("登録済みの見込み入金を除くと%d円です。", f.Proposed.Total)
	}
	r.Sources[0].Detail = detail + r.Sources[0].Detail
	if d.pending || f.UnknownFacts > 0 || f.CurrentUndated > 0 || len(s.budgetGapsThrough(q.Through)) > 0 {
		r.Text += "未確認の入出金や未配分・未設定の予算があるため、必要額は暫定です。"
	}
	summary = increaseSummary{
		Through: f.Through, AvailableFrom: f.AvailableFrom, TrialNet: f.TrialNet,
		Current: totalsForIncrease(f.Current, f.AvailableFrom), WithoutEstimated: totalsForIncrease(f.Proposed, f.AvailableFrom),
		ExcludedCount: f.ExcludedCount, UnknownFacts: f.UnknownFacts, UndatedBudgets: f.CurrentUndated, Pending: d.pending,
	}
	return r, summary, nil
}
