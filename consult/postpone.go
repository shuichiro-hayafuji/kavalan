package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// Postpone は登録済みの見込み請求間で購入一件の支払月を変更する。
// 手数料は変更先の請求だけに含め、利用月の購入額には足さない。
type Postpone struct {
	PurchaseID, From, To string
	Fee                  *int64
}
type Postponed struct {
	Impact                    *PostponeImpact `json:",omitempty"`
	Label, Use, Before, After string
	Amount, Fee               int64
}

func billKey(b Bill) string { return b.Key() }

func (s Snapshot) billWindow() domain.BillWindow {
	w := domain.BillWindow{Start: s.since(), End: s.End, Bills: s.Schedule.Bills, Settled: map[string]bool{}}
	for _, b := range w.Bills {
		k := b.Key()
		w.Settled[k] = s.Evidence[k].Included || s.linked[k] != ""
	}
	return w
}

func (s Snapshot) movableBills() []string { return s.billWindow().MovableBills() }

func (s *Snapshot) postpone(q Postpone) ([]Bill, *Postponed, error) {
	for i, p := range s.Purchases {
		if p.ID != q.PurchaseID {
			continue
		}
		a, z, err := s.billWindow().Postpone(domain.Purchase(p), q.From, q.To, q.Fee)
		if err != nil {
			return nil, nil, ErrSchedule
		}
		if *q.Fee > 0 {
			if s.Schedule.PostponementFees == nil {
				s.Schedule.PostponementFees = map[string]int64{}
			}
			s.Schedule.PostponementFees[q.To] += *q.Fee
		}
		s.Purchases[i].PaymentID = q.To

		return []Bill{a, z}, &Postponed{Label: p.Label, Use: p.Use, Before: a.Payment, After: z.Payment, Amount: p.Amount, Fee: *q.Fee}, nil
	}
	return nil, nil, ErrSchedule
}

// PostponeImpact は同じ家計の版から再計算した、反映前後の資金不足を示す。
type PostponeImpact struct {
	Through           string
	Matched           bool
	Planned, Required PostponeComparison
}
type PostponeComparison struct {
	Current, Proposed Coverage
	Relief            []ReliefWindow   `json:",omitempty"`
	FirstIncrease     *FundingIncrease `json:",omitempty"`
	WithoutFee        *Coverage        `json:",omitempty"`
	DebitFirstGap     int64
}

func (p Postponed) compare(before, after forecast.Report, matched bool) PostponeComparison {
	a, z := summarizeFunding(before, ""), summarizeFunding(after, "")
	out := PostponeComparison{Current: planCoverage(a), Proposed: planCoverage(z)}
	// 銀行明細と同時に照合した場合、二重計上の解消分を延期の効果に含めない。
	if !matched {
		out.Relief = reliefWindows(a, z)
		out.FirstIncrease = firstFundingIncrease(a, z)
		if p.Fee > 0 {
			out.WithoutFee = &Coverage{}
		}
	}
	for _, d := range after.Days {
		if d.Date == p.After {
			out.DebitFirstGap = d.DebitFirstGap
		}
		if out.WithoutFee == nil || d.Closing >= 0 {
			continue
		}
		// 未補填の日末残高から、追加手数料だけを除いた場合の最大不足額を取る。
		gap := -d.Closing
		if d.Date >= p.After {
			gap -= p.Fee
		}
		if gap > out.WithoutFee.Total {
			out.WithoutFee.Total = gap
			if out.WithoutFee.FirstDeadline == "" {
				out.WithoutFee.FirstDeadline = d.Date
			}
		}
	}
	return out
}
