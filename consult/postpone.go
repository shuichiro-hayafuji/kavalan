package consult

import "github.com/shuichiro-hayafuji/kavalan/forecast"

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

func billKey(b Bill) string { return "bill/" + b.Card + "/" + b.Payment[:7] }

func (s Snapshot) movableBills() []string {
	var keys []string
	for _, b := range s.Schedule.Bills {
		if len(b.Payment) != 10 || b.Confirmed || b.Payment < s.since() || b.Payment > s.End {
			continue
		}
		k := billKey(b)
		if !s.Evidence[k].Included && s.linked[k] == "" {
			keys = append(keys, k)
		}
	}
	return keys
}

func (s *Snapshot) postpone(q Postpone) ([]Bill, *Postponed, error) {
	if q.Fee == nil || *q.Fee < 0 || *q.Fee > 999999999 {
		return nil, nil, ErrSchedule
	}
	allowed := map[string]bool{}
	for _, k := range s.movableBills() {
		allowed[k] = true
	}
	if !allowed[q.From] || !allowed[q.To] {
		return nil, nil, ErrSchedule
	}
	var a, z Bill
	for _, b := range s.Schedule.Bills {
		if len(b.Payment) != 10 {
			return nil, nil, ErrSchedule
		}
		switch billKey(b) {
		case q.From:
			a = b
		case q.To:
			z = b
		}
	}
	if a.Card != z.Card || a.Payment >= z.Payment || z.Amount < 0 || z.Amount > 999999999 {
		return nil, nil, ErrSchedule
	}
	for i, p := range s.Purchases {
		if p.ID != q.PurchaseID {
			continue
		}
		if p.Method != "card" || p.PaymentID != q.From || p.Amount <= 0 || p.Amount > a.Amount || p.Amount > 999999999-*q.Fee-z.Amount {
			return nil, nil, ErrSchedule
		}
		if *q.Fee > 0 {
			if s.Schedule.PostponementFees == nil {
				s.Schedule.PostponementFees = map[string]int64{}
			}
			s.Schedule.PostponementFees[q.To] += *q.Fee
		}
		s.Purchases[i].PaymentID = q.To
		a.Amount -= p.Amount
		z.Amount += p.Amount + *q.Fee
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
