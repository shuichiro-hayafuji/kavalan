package application

import (
	"fmt"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Fact = domain.Fact

// Evidence は取り込み根拠。相談AIの照会結果には含めない。
type Evidence struct {
	Source   string
	Included bool
}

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

// Reconciliation は確認用の複製に対してのみ実行する。確定までは元の台帳を更新しない。
type Reconciliation struct {
	Facts        []Fact
	Evidence     map[string]Evidence
	Refs, Linked map[string]string
	Decisions    map[string]bool
}

// 判断は照合時の支払日と金額に限定する。どちらかが変われば再確認する。
func PairKey(a, b Fact) string {
	if domain.BankIncome(a) {
		return fmt.Sprintf("income/%q/%q/%s/%d/%q/%s/%d/%q/%s", a.ID, b.ID, a.Date, *a.Yen, a.Category, b.Date, *b.Yen, b.Category, b.Confidence)
	}
	if domain.ManualDebit(b) {
		return fmt.Sprintf("debit/%q/%q/%s/%d/%q/%q/%s", a.ID, b.ID, a.Date, *a.Yen, a.Category, b.Category, b.Confidence)
	}
	return fmt.Sprintf("%d:%s%s/%s/%d", len(a.ID), a.ID, b.ID, a.Date, *a.Yen)
}

func (s *Reconciliation) Resolve(choices []Decision, touched map[string]bool, visit func(Pair, bool)) ([]Pair, error) {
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
	for payment, id := range s.Refs {
		refs[id] = payment
	}
	referenced := map[string]Fact{}
	prior := map[string][]Fact{}
	indexed := map[payment][]Fact{}
	incomes := map[string][]Fact{}
	for _, f := range s.Facts {
		if id := s.Refs[f.ID]; id != "" {
			referenced[id] = f
		}
		if csv := s.Linked[f.ID]; csv != "" {
			prior[csv] = append(prior[csv], f)
		}
		if domain.PlannedIncome(f) {
			incomes[f.Date] = append(incomes[f.Date], f)
		}
		if domain.ManualDebit(f) || domain.ManagedID(f.ID) && f.Date != "" && f.Yen != nil && *f.Yen < 0 {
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
		if bill, ok := referenced[f.ID]; ok && (touched[f.ID] || touched[bill.ID]) && s.Linked[bill.ID] != f.ID {
			check = append(check, bill)
		}
		for _, bill := range check {
			if domain.DebitMatch(f, bill) || domain.IncomeMatch(f, bill) {
				continue
			}
			k := key{f.ID, bill.ID}
			if same, ok := input[k]; ok {
				if same {
					return nil, ErrCandidate
				}
				if refs[f.ID] == bill.ID {
					delete(s.Refs, bill.ID)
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
		if domain.PotentialCSV(f) {
			for _, b := range indexed[payment{f.Date, *f.Yen}] {
				if domain.DebitMatch(f, b) {
					candidates = append(candidates, b)
				}
			}
		} else if domain.BankIncome(f) {
			d, err := time.Parse(time.DateOnly, f.Date)
			if err != nil {
				return nil, ErrCandidate
			}
			for offset := -7; offset <= 7; offset++ {
				for _, b := range incomes[d.AddDate(0, 0, offset).Format(time.DateOnly)] {
					if !domain.IncomeMatch(f, b) {
						continue
					}
					candidates = append(candidates, b)
				}
			}
		}
		for _, bill := range candidates {
			k := key{f.ID, bill.ID}
			id := PairKey(f, bill)
			// 新たに対応した単発の出金と入金は、無関係な操作で過去の取引まで再審査しない。
			if _, known := s.Decisions[id]; !known && (domain.BankIncome(f) || domain.ManualDebit(bill)) && !touched[f.ID] && !touched[bill.ID] && s.Linked[bill.ID] != f.ID {
				continue
			}
			same, ok := input[k]
			// 本人が別の明細を選んだ場合や指定先を否定した場合は、古い指定を再適用しない。
			if ref := s.Refs[bill.ID]; ok && ref != "" && ((same && ref != f.ID) || (!same && ref == f.ID)) {
				delete(s.Refs, bill.ID)
			}
			if ok {
				delete(input, k)
			} else {
				same, ok = s.Decisions[id]
			}
			canLink := f.Confidence != "unknown" && bill.Confidence != "unknown" && (bill.Confidence != "confirmed" || f.Confidence == "confirmed")
			// 前回照合した別の取引には重ねて紐づけない。
			if existing := s.Linked[bill.ID]; existing != "" && existing != f.ID {
				canLink = false
			}
			for _, prev := range prior[f.ID] {
				if prev.ID != bill.ID {
					canLink = false
				}
			}
			if !ok && domain.PotentialCSV(f) && canLink && f.Confidence == "confirmed" && refs[f.ID] == bill.ID {
				same, ok = true, true
			}
			if old, exists := s.Decisions[id]; exists && old != same && (!old || canLink) {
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
			if s.Evidence[bill.ID].Included && !s.Evidence[f.ID].Included && s.Linked[bill.ID] == "" && bill.Date == f.Date {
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
	s.Decisions = decisions
	s.Linked = links
	return unresolved, nil
}

// Change は本人が保存済みの照合判断を変更できるか確認する。
func (s Reconciliation) Change(in Decision) (Pair, string, bool, bool, error) {
	var csv, plan Fact
	for _, f := range s.Facts {
		if f.ID == in.CSV {
			csv = f
		}
		if f.ID == in.Scheduled {
			plan = f
		}
	}
	if !domain.DebitMatch(csv, plan) && !domain.IncomeMatch(csv, plan) {
		return Pair{}, "", false, false, ErrCandidate
	}
	key := PairKey(csv, plan)
	prev, known := s.Decisions[key]
	same := in.Choice == "same"
	if !known || (!same && in.Choice != "distinct") || prev == same {
		return Pair{}, "", false, false, ErrCandidate
	}
	if same {
		for _, id := range s.Linked {
			if id == csv.ID {
				return Pair{}, "", false, false, ErrCandidate
			}
		}
	}
	if same && s.Linked[plan.ID] != "" {
		return Pair{}, "", false, false, ErrCandidate
	}
	return Pair{csv, plan, s.Evidence[csv.ID].Source, true}, key, prev, same, nil
}
