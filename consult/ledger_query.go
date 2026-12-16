package consult

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// LedgerTotals は利用日で集計する。支払元や品名は返さない。
type LedgerTotals struct {
	Start, End                                 string
	Income, Purchases, Net                     int64
	IncomeCount, PurchaseCount, EstimatedCount int
	Partial                                    bool
}

func (s Snapshot) ledgerTotals(start, end string) (LedgerTotals, error) {
	row := LedgerTotals{Start: start, End: end}
	for _, f := range s.Facts {
		if s.linked[f.ID] != "" || f.Date < start || f.Date > end || f.Yen == nil || *f.Yen <= 0 {
			continue
		}
		switch f.Confidence {
		case "estimated":
			row.EstimatedCount++
		case "confirmed":
			if row.Income > math.MaxInt64-*f.Yen {
				return LedgerTotals{}, ErrCandidate
			}
			row.Income += *f.Yen
			row.IncomeCount++
		}
	}
	for _, p := range s.Purchases {
		if p.Use < start || p.Use > end {
			continue
		}
		if p.Amount <= 0 || row.Purchases > math.MaxInt64-p.Amount {
			return LedgerTotals{}, ErrCandidate
		}
		row.Purchases += p.Amount
		row.PurchaseCount++
	}
	row.Net = row.Income - row.Purchases
	return row, nil
}

func (s Snapshot) ledgerQuery(q Query) (Selection, error) {
	one := q.Kind == "ledger_period" || q.Kind == "ledger_pair"
	if q.Category != "" || one && q.Start != q.End {
		return Selection{}, ErrCandidate
	}
	periods, e := s.ledgerPeriods()
	if e != nil {
		return Selection{}, e
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	for i, p := range periods {
		if p.End < r.Start || p.Start > r.End {
			continue
		}
		if one && len(r.LedgerTotals) == 0 {
			r.Start, r.End = p.Start, p.End
			if q.Kind == "ledger_pair" && i+1 < len(periods) {
				r.End = periods[i+1].End
			}
		}
		row, e := s.ledgerTotals(max(r.Start, p.Start), min(r.End, p.End))
		if e != nil {
			return Selection{}, e
		}
		first, _ := time.Parse(time.DateOnly, row.Start)
		last, _ := time.Parse(time.DateOnly, row.End)
		row.Partial = first.Day() != s.Anchor || last.AddDate(0, 0, 1).Day() != s.Anchor
		r.LedgerTotals = append(r.LedgerTotals, row)
	}
	if len(r.LedgerTotals) == 0 {
		return Selection{}, ErrCandidate
	}
	return r, nil
}

func (r Selection) LedgerDescription(pair bool) string {
	var b strings.Builder
	b.WriteString("登録済みの購入額を利用日で集計し、確定入金から引きました。カード引落・チャージ・ATM出金は重ねて引きません。口座残高や使える額とは異なります。")
	for _, row := range r.LedgerTotals {
		b.WriteString("\n" + sourcePeriod(row.Start, row.End))
		if row.Partial {
			b.WriteString("（期間の一部）")
		}
		if row.PurchaseCount+row.IncomeCount == 0 {
			b.WriteString("　確定入金と購入の登録なし")
		} else {
			fmt.Fprintf(&b, "　確定入金 %d件 %d円、購入 %d件 %d円、差引 %d円", row.IncomeCount, row.Income, row.PurchaseCount, row.Purchases, row.Net)
		}
		if row.EstimatedCount > 0 {
			fmt.Fprintf(&b, "。見込み入金%d件は除外", row.EstimatedCount)
		}
	}
	if pair && len(r.LedgerTotals) == 1 {
		b.WriteString("\n翌期は記録範囲外です。")
	}
	return b.String()
}
