package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type BudgetSlot = domain.BudgetSlot
type NewBudgetRow = domain.NewBudgetRow
type NewBudgetPreview struct {
	Version string
	Rows    []NewBudgetRow
}

func (s Snapshot) budgetWindow() domain.BudgetWindow {
	return domain.BudgetWindow{Start: s.since(), End: s.End, Anchor: s.Anchor, Budgets: s.projectionBudgets()}
}
func (s Snapshot) slots(q Query) ([]BudgetSlot, error) {
	return s.budgetWindow().Slots(q.Category, q.Start, q.End)
}
func newBudgetID(row NewBudgetRow) string {
	return fmt.Sprintf("budget/%s/%x", row.Start, sha256.Sum256([]byte(row.Category)))
}
func (s Snapshot) newDifference(row NewBudgetRow) (Difference, error) {
	return s.budgetWindow().NewDifference(newBudgetID(row), row)
}

// 予算額の変更に先立ち、新規行と未配分からの切り替えを複製上で検証する。
func (s Snapshot) prepareProposal(diffs []Difference) (Snapshot, error) {
	copied := false
	for index, d := range diffs {
		if d.Hold != nil {
			if index != 0 {
				return Snapshot{}, ErrChange
			}
			found := false
			for i, b := range s.Budgets {
				if b.ID != d.ID {
					continue
				}
				expected, e := s.holdDifference(b, HoldPreview{Scheduled: d.Hold.PreviousMode != "", Mode: d.Hold.Mode, Payment: d.Hold.Payment})
				if e == nil && d.After != expected.Before && d.After >= b.Spent && d.After <= 999999999 {
					expected.After = d.After
					expected.Delta = d.After - b.Limit
					expected.Hold.Remaining = d.After - b.Spent
				}
				if e != nil || !reflect.DeepEqual(d, expected) {
					return Snapshot{}, ErrStale
				}
				s.Budgets = append([]Budget(nil), s.Budgets...)
				mode := d.Hold.Mode
				if mode == "" {
					mode = "hold"
				} else if !s.validRedistribution(d) {
					return Snapshot{}, ErrChange
				}
				s.Budgets[i].Mode, s.Budgets[i].Payment = mode, d.Hold.Payment
				copied, found = true, true
				break
			}
			if !found {
				return Snapshot{}, ErrStale
			}
			continue
		}
		if d.New == nil {
			continue
		}
		if diffs[0].Hold != nil {
			return Snapshot{}, ErrChange
		}
		valid, e := s.newDifference(*d.New)
		if e != nil || !reflect.DeepEqual(valid, d) {
			return Snapshot{}, ErrChange
		}
		if !copied {
			s.Budgets = append([]Budget(nil), s.Budgets...)
			copied = true
		}
		for _, b := range s.Budgets {
			if b.ID == d.ID {
				return Snapshot{}, ErrChange
			}
		}
		mode := d.New.Mode
		if mode == "rate" {
			mode = "daily"
		}
		s.Budgets = append(s.Budgets, Budget{ID: d.ID, Category: d.Category, Start: d.Start, End: d.End, Mode: mode, Payment: d.New.Payment})
	}
	return s, nil
}

func (s Snapshot) newBudget(q NewBudgetPreview) (Proposal, error) {
	if q.Version != s.Version {
		return Proposal{}, ErrStale
	}
	if len(q.Rows) < 1 || len(q.Rows) > maxNewRows {
		return Proposal{}, ErrChange
	}
	window := s.budgetWindow()
	var diffs []Difference
	for _, r := range q.Rows {
		d, e := window.NewDifference(newBudgetID(r), r)
		if e != nil {
			return Proposal{}, e
		}
		diffs = append(diffs, d)
	}
	return s.previousProposal(diffs, nil)
}

var newAmount = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 ]*(` + cardYen + `)円?(?:なら|で|にして|で試算して)?[。?？]?$`)

func (s Snapshot) reviseNew(question string, previous []string, pending *fundingSelection) (Reply, bool, error) {
	m := newAmount.FindStringSubmatch(narrowNumbers(strings.TrimSpace(question)))
	if m == nil || len(previous) == 0 {
		return Reply{}, false, nil
	}
	var last historyItem
	if json.Unmarshal([]byte(previous[len(previous)-1]), &last) != nil || last.Card != nil {
		return Reply{}, false, nil
	}
	for _, option := range last.Alternatives {
		for _, d := range option {
			if d.New == nil {
				continue
			}
			reply := Reply{Version: s.Version, LocalPreview: true}
			if pending != nil && (pending.trial != nil || pending.shift != nil || pending.waitingDate) {
				reply.Text = "予算と補填のどちらの金額を変えますか？ 対象と金額を一緒に教えてください。"
				return reply, true, nil
			}
			if len(last.Alternatives) != 1 || len(option) != 1 {
				reply.Text = "どの期間のどの費目を変更しますか？ 日額か期間総額かも教えてください。"
				return reply, true, nil
			}
			row := *d.New
			n := cardAmount(m[1])
			row.Yen = &n
			proposal, e := s.newBudget(NewBudgetPreview{Version: s.Version, Rows: []NewBudgetRow{row}})
			if e != nil {
				return Reply{}, true, e
			}
			reply.Proposals = []Proposal{proposal}
			reply.Sources = []Source{newBudgetSource(proposal)}
			if pending != nil {
				return s.compareProposalFunding(reply, *pending, 0, 1)
			}
			reply.Text = "直前の新規予算案の期間と配分方法を維持し、金額だけを変更しました。まだ反映していません。"
			return reply, true, nil
		}
	}
	return Reply{}, false, nil
}

func newBudgetSource(p Proposal) Source {
	var scopes []string
	for _, d := range p.Result.Differences {
		scopes = append(scopes, d.Category+" ・ "+sourcePeriod(d.Start, d.End))
	}
	return source("未設定の予算を試算", strings.Join(scopes, "、"), "登録済みの予算と入出金は維持。追加する予算だけを含めて残高と補填額を再計算。")
}
