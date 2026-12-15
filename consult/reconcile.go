package consult

import (
	"fmt"
	"strings"
	"time"
)

// Decision は照合対象の組み合わせに対する本人の判断。
type Decision struct {
	CSV, Scheduled string
	Choice         string
}

type Pair struct {
	CSV, Scheduled Fact
	CSVSource      string
	CanLink        bool
}

func potentialCSV(f Fact) bool {
	return strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen < 0
}

func manualDebit(f Fact) bool {
	return !managedID(f.ID) && !strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen < 0 && (f.Confidence == "estimated" || f.Confidence == "confirmed")
}

func debitMatch(csv, plan Fact) bool {
	return potentialCSV(csv) && samePayment(csv, plan) && (managedID(plan.ID) || csv.Confidence == "confirmed" && manualDebit(plan))
}

// 銀行の確定入金と、単発・繰り返しの予定を照合する。近い日付でも自動統合しない。
func bankIncome(f Fact) bool {
	return strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen > 0 && f.Confidence == "confirmed"
}
func plannedIncome(f Fact) bool {
	return (!managedID(f.ID) || strings.HasPrefix(f.ID, "series/")) && !strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen > 0 && (f.Confidence == "estimated" || f.Confidence == "confirmed")
}
func incomeMatch(a, b Fact) bool {
	if !bankIncome(a) || !plannedIncome(b) || a.Category != b.Category && *a.Yen != *b.Yen {
		return false
	}
	day, e := time.Parse(time.DateOnly, a.Date)
	other, err := time.Parse(time.DateOnly, b.Date)
	return e == nil && err == nil && day.Sub(other).Abs() <= 7*24*time.Hour
}

// 判断は照合時の支払日と金額に限定する。どちらかが変われば再確認する。
func pairKey(a, b Fact) string {
	if bankIncome(a) {
		return fmt.Sprintf("income/%q/%q/%s/%d/%q/%s/%d/%q/%s", a.ID, b.ID, a.Date, *a.Yen, a.Category, b.Date, *b.Yen, b.Category, b.Confidence)
	}
	if manualDebit(b) {
		return fmt.Sprintf("debit/%q/%q/%s/%d/%q/%q/%s", a.ID, b.ID, a.Date, *a.Yen, a.Category, b.Category, b.Confidence)
	}
	return fmt.Sprintf("%d:%s%s/%s/%d", len(a.ID), a.ID, b.ID, a.Date, *a.Yen)
}

// reconcile は現在も有効な組だけを残し、必要な判断が揃うまで保存を止める。
// 照合した行はCSV側だけで計上し、予定の内訳自体は残す。
func (s *Snapshot) reconcile(choices []Decision) ([]Pair, error) {
	return s.reconcileRows(choices, nil)
}

func (s *Snapshot) reconcileRows(choices []Decision, touched map[string]bool) ([]Pair, error) {
	return s.resolvePairs(choices, touched, nil)
}

func (s *Snapshot) resolvePairs(choices []Decision, touched map[string]bool, visit func(Pair, bool)) ([]Pair, error) {
	type key struct{ csv, scheduled string }
	type payment struct {
		date string
		yen  int64
	}
	input := map[key]bool{}
	for _, d := range choices {
		k := key{d.CSV, d.Scheduled}
		if _, ok := input[k]; ok {
			return nil, ErrCandidate
		}
		if d.Choice != "same" && d.Choice != "distinct" {
			return nil, ErrCandidate
		}
		input[k] = d.Choice == "same"
	}
	// 本人が指定した取得元と取引IDが一致し、日付と金額も一致するときだけ自動で照合する。
	refs := map[string]string{}
	for payment, id := range s.Food.Refs {
		refs[id] = payment
	}
	referenced := map[string]Fact{}
	prior := map[string][]Fact{}
	indexed := map[payment][]Fact{}
	incomes := map[string][]Fact{}
	for _, f := range s.Facts {
		if id := s.Food.Refs[f.ID]; id != "" {
			referenced[id] = f
		}
		if csv := s.linked[f.ID]; csv != "" {
			prior[csv] = append(prior[csv], f)
		}
		if plannedIncome(f) {
			incomes[f.Date] = append(incomes[f.Date], f)
		}
		if manualDebit(f) || managedID(f.ID) && f.Date != "" && f.Yen != nil && *f.Yen < 0 {
			k := payment{f.Date, *f.Yen}
			indexed[k] = append(indexed[k], f)
		}
	}
	used := map[string]bool{}
	decisions := map[string]bool{}
	links := map[string]string{}
	var unresolved []Pair
	for _, f := range s.Facts {
		// 指定された明細と支払いが一致しないときは、登録順を問わず確認する。
		check := prior[f.ID]
		if bill, ok := referenced[f.ID]; ok && (touched[f.ID] || touched[bill.ID]) && s.linked[bill.ID] != f.ID {
			check = append(check, bill)
		}
		for _, bill := range check {
			if debitMatch(f, bill) || incomeMatch(f, bill) {
				continue
			}
			k := key{f.ID, bill.ID}
			if same, ok := input[k]; ok {
				if same {
					return nil, ErrCandidate
				}
				if refs[f.ID] == bill.ID {
					delete(s.Food.Refs, bill.ID)
				}
				delete(input, k)
			} else {
				if len(unresolved) >= 1000 {
					return nil, ErrLimit
				}
				unresolved = append(unresolved, Pair{f, bill, s.Evidence[f.ID].Source, false})
			}
		}
		var candidates []Fact
		if potentialCSV(f) {
			for _, b := range indexed[payment{f.Date, *f.Yen}] {
				if debitMatch(f, b) {
					candidates = append(candidates, b)
				}
			}
		} else if bankIncome(f) {
			d, err := time.Parse(time.DateOnly, f.Date)
			if err != nil {
				return nil, ErrCandidate
			}
			for offset := -7; offset <= 7; offset++ {
				for _, b := range incomes[d.AddDate(0, 0, offset).Format(time.DateOnly)] {
					if !incomeMatch(f, b) {
						continue
					}
					candidates = append(candidates, b)
				}
			}
		}
		for _, bill := range candidates {
			k := key{f.ID, bill.ID}
			id := pairKey(f, bill)
			// 新たに対応した単発の出金と入金は、無関係な操作で過去の取引まで再審査しない。
			if _, known := s.decisions[id]; !known && (bankIncome(f) || manualDebit(bill)) && !touched[f.ID] && !touched[bill.ID] && s.linked[bill.ID] != f.ID {
				continue
			}
			same, ok := input[k]
			// 本人が別の明細を選んだ場合や指定先を否定した場合は、古い指定を再適用しない。
			if ref := s.Food.Refs[bill.ID]; ok && ref != "" && ((same && ref != f.ID) || (!same && ref == f.ID)) {
				delete(s.Food.Refs, bill.ID)
			}
			if ok {
				delete(input, k)
			} else {
				same, ok = s.decisions[id]
			}
			canLink := f.Confidence != "unknown" && bill.Confidence != "unknown" && (bill.Confidence != "confirmed" || f.Confidence == "confirmed")
			// 前回照合した別の取引には重ねて紐づけない。
			if existing := s.linked[bill.ID]; existing != "" && existing != f.ID {
				canLink = false
			}
			for _, prev := range prior[f.ID] {
				if prev.ID != bill.ID {
					canLink = false
				}
			}
			if !ok && potentialCSV(f) && canLink && f.Confidence == "confirmed" && refs[f.ID] == bill.ID {
				same, ok = true, true
			}
			if old, exists := s.decisions[id]; exists && old != same && (!old || canLink) {
				return nil, ErrCandidate
			}
			if !ok || same && !canLink {
				if len(unresolved) >= 1000 {
					return nil, ErrLimit
				}
				unresolved = append(unresolved, Pair{f, bill, s.Evidence[f.ID].Source, canLink})
				continue
			}
			if visit != nil {
				visit(Pair{f, bill, s.Evidence[f.ID].Source, canLink}, same)
			}
			decisions[id] = same
			if !same {
				continue
			}
			if used[f.ID] || links[bill.ID] != "" {
				return nil, ErrCandidate
			}
			if s.Evidence[bill.ID].Included && !s.Evidence[f.ID].Included && s.linked[bill.ID] == "" && bill.Date == f.Date {
				// 照合済みの入出金をCSVへ移すときも、反映済みの扱いを引き継ぐ。
				proof := s.Evidence[f.ID]
				proof.Included = true
				s.Evidence[f.ID] = proof
			}
			used[f.ID] = true
			links[bill.ID] = f.ID
		}
	}
	if len(input) > 0 {
		return nil, ErrCandidate
	}
	// 自動照合が候補より後に確定する場合も、同じ明細や予定を二度選ばせない。
	for i, p := range unresolved {
		if used[p.CSV.ID] || links[p.Scheduled.ID] != "" {
			unresolved[i].CanLink = false
		}
	}
	s.decisions = decisions
	s.linked = links
	return unresolved, nil
}

func (s *Snapshot) matchedPayments(touched map[string]bool) (income, debits []Pair) {
	if len(touched) > 0 {
		actual := map[string]Fact{}
		for _, f := range s.Facts {
			if bankIncome(f) || potentialCSV(f) {
				actual[f.ID] = f
			}
		}
		for _, f := range s.Facts {
			id := s.linked[f.ID]
			if csv, ok := actual[id]; ok && (touched[id] || touched[f.ID]) {
				pair := Pair{csv, f, s.Evidence[id].Source, true}
				if bankIncome(csv) {
					income = append(income, pair)
				} else {
					debits = append(debits, pair)
				}
			}
		}
	}
	return income, debits
}
