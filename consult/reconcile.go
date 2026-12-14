package consult

import (
	"fmt"
	"strings"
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

// 判断は照合時の支払日と金額に限定する。どちらかが変われば再確認する。
func pairKey(a, b Fact) string {
	return fmt.Sprintf("%d:%s%s/%s/%d", len(a.ID), a.ID, b.ID, a.Date, *a.Yen)
}

// reconcile は現在も有効な組だけを残し、必要な判断が揃うまで保存を止める。
// 照合した行はCSV側だけで計上し、予定の内訳自体は残す。
func (s *Snapshot) reconcile(choices []Decision) ([]Pair, error) {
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
	prior := map[string][]Fact{}
	indexed := map[payment][]Fact{}
	for _, f := range s.Facts {
		if csv := s.linked[f.ID]; csv != "" {
			prior[csv] = append(prior[csv], f)
		}
		if managedID(f.ID) && f.Date != "" && f.Yen != nil && *f.Yen < 0 {
			k := payment{f.Date, *f.Yen}
			indexed[k] = append(indexed[k], f)
		}
	}
	used := map[string]bool{}
	decisions := map[string]bool{}
	links := map[string]string{}
	var unresolved []Pair
	for _, f := range s.Facts {
		for _, bill := range prior[f.ID] {
			if potentialCSV(f) && samePayment(f, bill) {
				continue
			}
			k := key{f.ID, bill.ID}
			if same, ok := input[k]; ok {
				if same {
					return nil, ErrCandidate
				}
				delete(input, k)
			} else {
				if len(unresolved) >= 1000 {
					return nil, ErrLimit
				}
				unresolved = append(unresolved, Pair{f, bill, s.Evidence[f.ID].Source, false})
			}
		}
		if !potentialCSV(f) {
			continue
		}
		for _, bill := range indexed[payment{f.Date, *f.Yen}] {
			k := key{f.ID, bill.ID}
			id := pairKey(f, bill)
			same, ok := input[k]
			if ok {
				delete(input, k)
			} else {
				same, ok = s.decisions[id]
			}
			canLink := f.Confidence != "unknown" && bill.Confidence != "unknown" && (bill.Confidence != "confirmed" || f.Confidence == "confirmed")
			if !ok && canLink && f.Confidence == "confirmed" && refs[f.ID] == bill.ID {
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
			decisions[id] = same
			if !same {
				continue
			}
			if used[f.ID] || links[bill.ID] != "" {
				return nil, ErrCandidate
			}
			if s.Evidence[bill.ID].Included && !s.Evidence[f.ID].Included && s.linked[bill.ID] == "" {
				// 照合済みの出金をCSVへ移すときも、反映済みの扱いを引き継ぐ。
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
	s.decisions = decisions
	s.linked = links
	return unresolved, nil
}
