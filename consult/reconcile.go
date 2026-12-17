package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Decision = application.Decision
type Pair = application.Pair

func managedID(id string) bool   { return domain.ManagedID(id) }
func samePayment(a, b Fact) bool { return domain.SamePayment(a, b) }
func potentialCSV(a Fact) bool   { return domain.PotentialCSV(a) }
func manualDebit(a Fact) bool    { return domain.ManualDebit(a) }
func debitMatch(a, b Fact) bool  { return domain.DebitMatch(a, b) }
func bankIncome(a Fact) bool     { return domain.BankIncome(a) }
func plannedIncome(a Fact) bool  { return domain.PlannedIncome(a) }
func incomeMatch(a, b Fact) bool { return domain.IncomeMatch(a, b) }

// reconcile は現在も有効な組だけを残し、必要な判断が揃うまで保存を止める。
// 照合した行はCSV側だけで計上し、予定の内訳自体は残す。
func (s *Snapshot) reconcile(choices []Decision) ([]Pair, error) {
	return s.reconcileRows(choices, nil)
}

func (s *Snapshot) reconcileRows(choices []Decision, touched map[string]bool) ([]Pair, error) {
	return s.resolvePairs(choices, touched, nil)
}

func (s *Snapshot) reconciliation() application.Reconciliation {
	return application.Reconciliation{Facts: s.Facts, Evidence: s.Evidence, Refs: s.Food.Refs, Linked: s.linked, Decisions: s.decisions}
}

func (s *Snapshot) resolvePairs(choices []Decision, touched map[string]bool, visit func(Pair, bool)) ([]Pair, error) {
	state := s.reconciliation()
	pairs, err := state.Resolve(choices, touched, visit)
	if err == nil {
		s.decisions, s.linked = state.Decisions, state.Linked
	}
	return pairs, err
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
				pair := Pair{CSV: csv, Scheduled: f, CSVSource: s.Evidence[id].Source, CanLink: true}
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
