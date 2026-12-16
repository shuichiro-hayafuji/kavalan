package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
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
	// 永続化済みのID規則は照会・提案時と共通にする。
	budgets, err := s.budgetWindow().Prepare(diffs, newBudgetID)
	if err == domain.ErrBudgetChanged {
		return Snapshot{}, ErrStale
	}
	if err != nil {
		return Snapshot{}, err
	}
	if len(budgets) > 0 {
		s.Budgets = make([]Budget, len(budgets))
		for i, b := range budgets {
			s.Budgets[i] = Budget(b)
		}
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
