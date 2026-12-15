package consult

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// BudgetEdit は直前の案の金額だけを変更する。配分方法と支払日は元の行から引き継ぐ。
type BudgetEdit struct {
	Category string
	Start    string `json:",omitempty"`
	Yen      *int64
}
type NewBudgetRevision struct {
	Version  string
	Edits    []BudgetEdit
	KeepFood bool
}

// 確認中の差分は採用可能な選択肢に含めない。
type newClarification struct {
	rows     []Difference
	amount   *int64
	keepFood bool
}

func lastNew(previous []string) []Difference {
	var last historyItem
	if len(previous) == 0 || json.Unmarshal([]byte(previous[len(previous)-1]), &last) != nil || last.Card != nil || len(last.Alternatives) != 1 {
		return nil
	}
	for _, d := range last.Alternatives[0] {
		if d.New == nil {
			return nil
		}
	}
	return last.Alternatives[0]
}

func (s Snapshot) editNew(rows []Difference, q NewBudgetRevision) (Proposal, string, error) {
	if q.Version != s.Version {
		return Proposal{}, "", ErrStale
	}
	if len(rows) == 0 || len(q.Edits) == 0 || len(q.Edits) > len(rows) {
		return Proposal{}, "", ErrChange
	}
	byIndex := map[int]*int64{}
	for _, change := range q.Edits {
		if change.Yen == nil || change.Category == "" || (change.Category == "食費" && q.KeepFood) {
			return Proposal{}, "", ErrChange
		}
		index := -1
		for i, d := range rows {
			if d.Category == change.Category && (change.Start == "" || change.Start == d.Start) {
				if index >= 0 {
					return Proposal{}, "", ErrChange
				}
				index = i
			}
		}
		if index < 0 || byIndex[index] != nil {
			return Proposal{}, "", ErrChange
		}
		byIndex[index] = change.Yen
	}
	next := NewBudgetPreview{Version: s.Version}
	var changes []string
	for i, d := range rows {
		if d.New == nil {
			return Proposal{}, "", ErrChange
		}
		row := *d.New
		if n := byIndex[i]; n != nil {
			unit := ""
			if row.Mode == "rate" {
				unit = "1日"
			}
			changes = append(changes, fmt.Sprintf("%sは%s%d円から%d円", row.Category, unit, *row.Yen, *n))
			row.Yen = n
		}
		next.Rows = append(next.Rows, row)
	}
	p, err := s.newBudget(next)
	if err != nil {
		return Proposal{}, "", err
	}
	return p, "直前の案から" + strings.Join(changes, "、") + "に変更して試算しました。指定のない費目と支払日は維持しています。", nil
}

var editStart = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})(?:からの?|の| )`)
var namedBudgetEdit = regexp.MustCompile(`^([^、0-9 ]{1,40}?)(?:だけ)?(?:を|は)(1日|日額|総額)?(` + cardYen + `)円(?:に|にして|に変更|で試算|なら)?$`)

const keepFoodPattern = `食費(?:はそのままで|を維持|は維持|を変えずに|はそのまま|を固定|は固定)`

var keepFoodMention = regexp.MustCompile(keepFoodPattern)
var keepFoodPrefix = regexp.MustCompile("^" + keepFoodPattern + `(?:して|したまま)?[、 ]*`)

func (s Snapshot) namedRevision(question string, previous []string, clarify *newClarification, pending *fundingSelection) (Reply, bool, error) {
	rows := lastNew(previous)
	if clarify != nil {
		rows = clarify.rows
	}
	if len(rows) == 0 {
		return Reply{}, false, nil
	}
	raw := strings.TrimRight(narrowNumbers(question), "？?。")
	keep := keepFoodPrefix.MatchString(raw) || clarify != nil && clarify.keepFood || pending != nil && pending.keepFood
	raw = keepFoodPrefix.ReplaceAllString(raw, "")
	reply := Reply{Version: s.Version, LocalPreview: true}
	ask := func(text string, n *int64) (Reply, bool, error) {
		reply = Reply{Version: s.Version, LocalPreview: true, Text: text}
		reply.newWait = &newClarification{rows, n, keep}
		reply.pendingFunding = pending
		return reply, true, nil
	}
	if m := newAmount.FindStringSubmatch(raw); m != nil && (pending == nil || pending.trial == nil && pending.shift == nil) {
		if len(rows) == 1 {
			if keep && rows[0].Category == "食費" {
				return ask("食費を維持する条件です。調整したい費目を指定してください。", nil)
			}
			if clarify == nil && !keepFoodPrefix.MatchString(narrowNumbers(question)) {
				return Reply{}, false, nil
			}
			raw = rows[0].Category + "を" + m[1] + "円"
		} else {
			n := cardAmount(m[1])
			return ask(fmt.Sprintf("%d円にする費目を教えてください。日額で作った費目は1日分、ほかは期間総額として扱います。", n), &n)
		}
	}
	q := NewBudgetRevision{Version: s.Version, KeepFood: keep}
	parts := strings.Split(raw, "、")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		start := ""
		if date := editStart.FindStringSubmatch(part); date != nil {
			start = date[1]
			part = part[len(date[0]):]
		}
		m := namedBudgetEdit.FindStringSubmatch(part)
		var name, unit string
		var n int64
		if m != nil {
			name, unit, n = m[1], m[2], cardAmount(m[3])
		} else if len(parts) == 1 && clarify != nil && clarify.amount != nil {
			name = strings.TrimSuffix(part, "です")
			n = *clarify.amount
		} else {
			return Reply{}, false, nil
		}
		var match *NewBudgetRow
		for _, d := range rows {
			if d.Category == name && (start == "" || d.Start == start) {
				if match != nil {
					return ask("同じ費目の期間が複数あります。開始日をYYYY-MM-DDの形式で付けて、費目と金額を指定してください。", nil)
				}
				match = d.New
			}
		}
		if match == nil {
			if start != "" || len(q.Edits) > 0 || clarify != nil && m != nil && !strings.HasPrefix(name, "未設定の") {
				return ask("直前の案で該当する費目と期間を確認できません。費目と金額を指定してください。", nil)
			}
			return Reply{}, false, nil
		}
		if keep && name == "食費" {
			return ask("食費を維持する条件と重なります。変更する費目と金額を確認してください。", nil)
		}
		if unit != "" && (unit == "総額") == (match.Mode == "rate") {
			return ask("直前の案と金額の単位が違います。日額と期間総額を確認してください。", nil)
		}
		q.Edits = append(q.Edits, BudgetEdit{Category: name, Start: start, Yen: &n})
	}
	p, msg, e := s.editNew(rows, q)
	if e != nil {
		return ask("同じ費目は一度だけ指定してください。", nil)
	}
	if pending != nil && (pending.waitingDate || pending.shift != nil || pending.trial != nil) {
		return ask("補填やカード払いも試算中です。予算だけで試す場合は、費目と配分方法を含めて新しい案を指定してください。", nil)
	}
	return s.revisionImpact(rows, p, msg, keep, pending)
}

func (s Snapshot) revisionImpact(rows []Difference, p Proposal, msg string, keep bool, pending *fundingSelection) (Reply, bool, error) {
	reply := Reply{Version: s.Version, LocalPreview: true, Proposals: []Proposal{p}, Sources: []Source{newBudgetSource(p)}}
	opts := fundingSelection{}
	if pending != nil {
		opts = *pending
	}
	opts.keepFood = keep
	reply, _, e := s.compareProposalFunding(reply, opts, 0, 1)
	if e != nil {
		return Reply{}, true, e
	}
	prior, err := s.previousProposal(rows, nil)
	if err != nil {
		return Reply{}, true, err
	}
	before, after := prior.Result.Impact.Proposed, p.Result.Impact.Proposed
	condition := "見込み入金を含む"
	if opts.timedRoom() {
		priorReply, _, err := s.compareProposalFunding(Reply{Version: s.Version, Proposals: []Proposal{prior}}, opts, 0, 1)
		if err != nil {
			return Reply{}, true, err
		}
		if len(priorReply.Funding) != 1 || len(reply.Funding) != 1 {
			return reply, true, nil
		}
		before = planCoverage(priorReply.Funding[0].Proposed)
		after = planCoverage(reply.Funding[0].Proposed)
		condition = "入出金の試算条件を維持"
	}
	if opts.exclude && !opts.timedRoom() {
		condition = "見込み入金を除く"
		if old := prior.Result.Impact.WithoutIncome; old != nil {
			before = old.Proposed
		}
		if updated := p.Result.Impact.WithoutIncome; updated != nil {
			after = updated.Proposed
		}
	}
	deadline := func(c Coverage) string {
		if c.FirstDeadline == "" {
			return "なし"
		}
		return c.FirstDeadline
	}
	comparison := fmt.Sprintf("直前の案 → 今回の案（%s）\n追加手取り　%d円 → %d円\n最初の入金期限　%s → %s", condition, before.Total, after.Total, deadline(before), deadline(after))
	reply.Text = msg + "\n" + comparison + "\n" + reply.Text
	return reply, true, nil
}
