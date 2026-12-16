package consult

import "strings"

// CardPurchase は本人が入力した購入と口座からの引落予定を並べて示す。
type CardPurchase struct {
	Purchase
	Payment string
	Linked  bool
}

type Assignment struct {
	PurchaseID string
	// Target は更新対象の請求ID、または個別に支払う場合の separate。
	Target string
}

func (s Snapshot) cardPurchases() []CardPurchase {
	payments := map[string]Fact{}
	for _, f := range s.Facts {
		payments[f.ID] = f
	}
	var out []CardPurchase
	for _, p := range s.Purchases {
		if p.Method != "card" {
			continue
		}
		f := payments[p.PaymentID]
		out = append(out, CardPurchase{p, f.Date, s.linked[p.PaymentID] != ""})
	}
	return out
}

// assign は利用日や予算消化額を維持したまま、個別出金を合算請求へ付け替える。
func (s *Snapshot) assign(in ScheduleInput, review *ScheduleReview) error {
	targets := map[string]Bill{}
	for _, b := range in.Bills {
		targets["bill/"+b.Card+"/"+b.Payment[:7]] = b
	}
	choices := map[string]string{}
	for _, a := range in.Assignments {
		if choices[a.PurchaseID] != "" || a.Target == "" {
			return ErrSchedule
		}
		choices[a.PurchaseID] = a.Target
	}
	taken := map[string]string{}
	for _, c := range s.cardPurchases() {
		if !strings.HasPrefix(c.PaymentID, "purchase/") || c.Linked {
			continue
		}
		target, chosen := choices[c.ID]
		if !chosen {
			for _, bill := range targets {
				if c.Use <= bill.Payment && c.Payment[:7] == bill.Payment[:7] {
					review.Unresolved = append(review.Unresolved, c)
					break
				}
			}
			continue
		}
		delete(choices, c.ID)
		if target == "separate" {
			continue
		}
		b, ok := targets[target]
		if !ok || c.Use > b.Payment {
			return ErrSchedule
		}
		taken[c.PaymentID] = target
		review.Assigned = append(review.Assigned, c)
	}
	if len(choices) > 0 {
		return ErrSchedule
	}
	if len(taken) == 0 {
		return nil
	}
	for i, p := range s.Purchases {
		if id, ok := taken[p.PaymentID]; ok {
			s.Purchases[i].PaymentID = id
		}
	}
	kept := s.Facts[:0]
	for _, f := range s.Facts {
		if _, ok := taken[f.ID]; ok {
			review.Changes = append(review.Changes, ScheduleChange{ID: f.ID, Before: &f})
			delete(s.Evidence, f.ID)
		} else {
			kept = append(kept, f)
		}
	}
	s.Facts = kept
	return nil
}
