package domain

import (
	"math"
	"strings"
)

type StopSelection struct{ positions map[string]int }

// StopTargets は負の定期支出を一意に特定する。曖昧な場合は先頭を1とした位置を返す。
func StopTargets(rules []Series, names []string) (StopSelection, int, error) {
	counts := map[string]int{}
	for _, rule := range rules {
		if rule.Yen < 0 {
			counts[rule.Category]++
		}
	}
	targets := map[string]int{}
	for i, name := range names {
		if strings.TrimSpace(name) == "" {
			return StopSelection{}, 0, ErrSchedule
		}
		if _, dup := targets[name]; dup || counts[name] != 1 {
			return StopSelection{}, i + 1, nil
		}
		targets[name] = i
	}
	return StopSelection{targets}, 0, nil
}

type StopPayments struct {
	FirstRetained, FirstSaving string
	RetainedYen                int64
	FirstByCategory            []string
	Omit                       map[string]bool
}

// PaymentsAfterStop は終了日までの利用分を保護し、その後の利用分のうち
// 支払いの見込みと一致したものだけを試算から除く。
func (s StopSelection) PaymentsAfterStop(cutoff, end string, lines []BillAllocation, bills []Bill, facts map[string]SourcedFact) (StopPayments, error) {
	targets := s.positions
	var out StopPayments
	if len(targets) > 1 {
		out.FirstByCategory = make([]string, len(targets))
	}
	// 終了日までの利用分で、終了後の残高に反映する支払いだけを拾う。
	used := map[string]bool{}
	retain := func(id string, amount int64) error {
		f := facts[id]
		if amount <= 0 || f.Date <= cutoff || f.Date > end || f.Confidence == "unknown" || f.Yen == nil || *f.Yen > -amount || f.Included {
			return nil
		}
		if out.FirstRetained == "" || f.Date < out.FirstRetained {
			out.FirstRetained = f.Date
			out.RetainedYen = 0
		}
		if f.Date == out.FirstRetained {
			if out.RetainedYen > math.MaxInt64-amount {
				return ErrSchedule
			}
			out.RetainedYen += amount
		}
		return nil
	}
	for _, l := range lines {
		if _, ok := targets[l.Category]; !ok || l.Yen >= 0 || l.Use > cutoff {
			continue
		}
		used[l.Key] = true
		if !l.Review && l.Remaining < 0 {
			if l.Remaining == math.MinInt64 {
				return StopPayments{}, ErrSchedule
			}
			if err := retain("series/"+l.Key, -l.Remaining); err != nil {
				return StopPayments{}, err
			}
		}
	}
	for _, bill := range bills {
		for key, n := range bill.Included {
			if used[key] {
				if len(bill.Payment) < 7 {
					return StopPayments{}, ErrSchedule
				}
				if err := retain("bill/"+bill.Card+"/"+bill.Payment[:7], n); err != nil {
					return StopPayments{}, err
				}
			}
		}
	}
	omit := map[string]bool{}
	first := ""
	for _, l := range lines {
		if _, ok := targets[l.Category]; !ok || l.Yen >= 0 || l.Use <= cutoff || l.Payment > end || l.Remaining >= 0 || l.Review {
			continue
		}
		id := "series/" + l.Key
		f := facts[id]
		if f.Confidence != "estimated" || f.Date != l.Payment || f.Category != l.Category || f.Yen == nil || *f.Yen != l.Remaining || f.Included {
			continue
		}
		omit["fact/"+id] = true
		if len(targets) > 1 {
			i := targets[l.Category]
			if out.FirstByCategory[i] == "" || l.Payment < out.FirstByCategory[i] {
				out.FirstByCategory[i] = l.Payment
			}
		}
		if first == "" || l.Payment < first {
			first = l.Payment
		}
	}

	if first != "" {
		out.FirstSaving = first
		out.Omit = omit
	}
	return out, nil
}
