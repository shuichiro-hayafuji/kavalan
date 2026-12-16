package consult

import (
	"encoding/json"
	"fmt"
)

// 上限の照会結果は採用できる案にしない。再計算のために直前の案だけを保持する。
func (p *fundingSelection) roomHistory(previous []string) []string {
	if p != nil && p.roomBasis != "" {
		return []string{p.roomBasis}
	}
	return previous
}

func (p *fundingSelection) timedRoom() bool {
	return p != nil && (len(p.delays) > 0 || p.trial != nil || len(p.moves) > 0) && (p.shift == nil || len(p.moves) > 0) && !p.waitingDate
}

func (p *fundingSelection) roomChoices() []string {
	var choices []string
	if len(p.delays) > 0 {
		choices = append(choices, "入金の仮定を解除")
	}
	if p.exclude {
		choices = append(choices, "見込み入金を含めて再計算")
	}
	if p.held {
		choices = append(choices, "別の収入として再試算")
	}
	if p.trial != nil {
		choices = append(choices, "仮の副業入金を解除")
	}
	if len(p.moves) > 0 {
		choices = append(choices, "カード払いを解除")
	}
	return choices
}

func (s Snapshot) timedDraftRoom(q DraftRoomRequest, previous []string, p *fundingSelection, keep bool) (Reply, error) {
	if q.Category != "交際費" && q.Category != "日用品" && q.Category != "食費" {
		return Reply{}, ErrChange
	}
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if p == nil {
		p = &fundingSelection{}
	}
	previous = p.roomHistory(previous)
	var item historyItem
	if len(previous) == 0 || json.Unmarshal([]byte(previous[len(previous)-1]), &item) != nil || item.Card != nil && len(p.moves) == 0 {
		return Reply{}, ErrStep
	}
	if len(item.Alternatives) > 1 {
		opts := *p
		opts.roomBasis = previous[len(previous)-1]
		out := Reply{Version: s.Version, LocalPreview: true, pendingFunding: &opts, Text: "先に試算する予算案を選んでください。"}
		for i := range item.Alternatives {
			out.DraftChoices = append(out.DraftChoices, fmt.Sprintf("%d案目", i+1))
		}
		return out, nil
	}
	if len(item.Alternatives) != 1 || len(item.Alternatives[0]) == 0 {
		return Reply{}, ErrStep
	}
	rows := item.Alternatives[0]
	trial, e := s.prepareProposal(rows)
	if e != nil {
		return Reply{}, e
	}
	trial.Budgets = append([]Budget(nil), trial.Budgets...)
	changes := map[string]Difference{}
	for _, d := range rows {
		changes[d.ID] = d
	}
	opts := *p
	opts.roomBasis = previous[len(previous)-1]
	r := Reply{Version: s.Version, LocalPreview: true, pendingFunding: &opts, holdLocal: rows[0].Hold != nil, DraftChoices: p.roomChoices()}
	fresh := rows[0].New != nil
	if fresh {
		opts.keepFood = keep || p.keepFood
		r.newWait = &newClarification{rows: rows, keepFood: keep || p.keepFood}
	}
	var targets []Budget
	for i, b := range trial.Budgets {
		d, changed := changes[b.ID]
		if changed {
			trial.Budgets[i].Limit = d.After
		}
		if b.Category != q.Category || b.End < s.since() || b.Start > s.End || q.Start != "" && q.Start != b.Start {
			continue
		}
		if fresh && !changed {
			continue
		}
		// 登録済みの予算では変更した期間に合わせ、ほかの月を勝手に選ばない。
		if q.Start == "" && !fresh {
			relevant := false
			for _, v := range rows {
				if b.Start <= v.End && v.Start <= b.End {
					relevant = true
					break
				}
			}
			if !relevant {
				continue
			}
		}
		targets = append(targets, trial.Budgets[i])
	}
	if len(targets) != 1 {
		r.Text = "未保存の案で対象を一つに絞れません。費目と予算の開始日を確認してください。"
		for _, b := range targets {
			r.DraftChoices = append(r.DraftChoices, "この案で"+b.Start+"の"+b.Category+"の上限は？")
		}
		return r, nil
	}
	b := targets[0]
	if b.Mode == "unknown" {
		r.Text = "この案では対象の予算を未配分に戻すため、残額の上限は計算できません。"
		return r, nil
	}
	conditions := p
	if !p.timedRoom() && !p.exclude {
		conditions = nil
	}
	room, e := trial.spendingLimit(RoomRequest{s.Version, b.ID}, conditions)
	if e != nil {
		return Reply{}, e
	}
	room.Draft = true
	r.Rooms = []SpendingRoom{room}
	r.Text = "未保存の案で" + b.Category + "だけを変え、ほかの予算を維持した試算です。"
	for _, change := range room.Delays {
		end := change.Date
		if change.Exclude {
			end = "期間内の入金なし"
		}
		r.Sources = append(r.Sources, source("見込み入金の試算", change.Original, change.Category+" → "+end))
	}
	r.Sources = append(r.Sources, source("未保存の予算案", b.Category+" ・ "+sourcePeriod(b.Start, b.End), "指定した入出金条件で"+s.End+"までの日末残高を確認。入金予定と予算は未変更。"))
	if b.Category == "食費" {
		r.describeFood(trial, fresh, rows)
		return r, nil
	}
	if room.WithoutIncome != nil {
		r.Text += "見込み入金を含む場合と、すべて除く場合を比較します。"
	}
	if room.Reserved > 0 {
		r.Text += fmt.Sprintf("カード払いに回す%d円は残額から除きました。", room.Reserved)
	}
	if !room.Feasible {
		if room.WithoutIncome != nil {
			r.Text += "見込み入金を含めても、"
		}
		r.Text += fmt.Sprintf("%sの残りを使わなくても、追加手取りが%d円必要です。", b.Category, room.MinimumTotal)
		return r, nil
	}
	if alt := room.WithoutIncome; alt != nil {
		r.Text += fmt.Sprintf("見込み入金を含む残額の上限は%d円です。", room.Maximum)
		if alt.Feasible {
			r.Text += fmt.Sprintf("除くと%d円です。", alt.Maximum)
		} else {
			r.Text += fmt.Sprintf("除くと、残りを使わなくても%d円不足します。", alt.MinimumTotal)
		}
	} else {
		r.Text += fmt.Sprintf("この条件で使える残額の上限は%d円です。", room.Maximum)
	}
	// 同じ費目の残額を確保する案では、登録済みの予算額を維持する。
	if changes[b.ID].Hold != nil {
		return r, nil
	}
	if changes[b.ID].New != nil && changes[b.ID].New.Mode == "rate" || item.Daily != nil && item.Daily.BudgetID == b.ID {
		return r, nil
	}
	if room.WithoutIncome != nil {
		if room.Spent <= 999999999-room.Maximum {
			r.DraftChoices = append(r.DraftChoices, "見込み入金を含む上限で試算して")
		}
		if alt := room.WithoutIncome; alt.Feasible && room.Spent <= 999999999-alt.Maximum {
			r.DraftChoices = append(r.DraftChoices, "見込み入金を除いた上限で試算して")
		}
	} else if room.Spent+room.Reserved <= 999999999-room.Maximum {
		r.DraftChoices = append([]string{"この上限で試算して"}, r.DraftChoices...)
	} else {
		return r, nil
	}
	if len(r.DraftChoices) > 0 {
		r.roomID = b.ID
	}
	return r, nil
}

func (s Snapshot) timedLimitProposal(id, mode string, p *fundingSelection) (Reply, error) {
	var item historyItem
	if json.Unmarshal([]byte(p.roomBasis), &item) != nil || len(item.Alternatives) != 1 {
		return Reply{}, ErrStep
	}
	rows := item.Alternatives[0]
	trial, e := s.prepareProposal(rows)
	if e != nil {
		return Reply{}, e
	}
	var target Budget
	for _, b := range trial.Budgets {
		if b.ID == id {
			target = b
		}
	}
	if id == "" || target.ID == "" {
		return Reply{Version: s.Version, LocalPreview: true, pendingFunding: p, Text: "適用できる上限がありません。試算条件を解除するか、対象費目を指定してください。", DraftChoices: p.roomChoices()}, nil
	}
	r, e := s.timedDraftRoom(DraftRoomRequest{s.Version, target.Category, target.Start}, nil, p, p.keepFood)
	if e != nil || r.roomID != id {
		return r, e
	}
	room := r.Rooms[0]
	opts := *p
	opts.roomBasis = ""
	if alt := room.WithoutIncome; alt != nil {
		switch mode {
		case "exclude":
			if !alt.Feasible {
				r.Text += "見込み入金を除いた上限はありません。"
				return r, nil
			}
			room.RoomLimit = *alt
			opts.exclude = true
		case "include":
		default:
			r.Text += "見込み入金を含む場合と除く場合のどちらで試算しますか？"
			return r, nil
		}
	} else if mode != "" {
		r.Text += "同じ試算条件を使う場合は「この上限で試算して」を選んでください。"
		return r, nil
	}
	if room.Spent+room.Reserved > 999999999-room.Maximum {
		return r, nil
	}
	limit := room.Spent + room.Reserved + room.Maximum
	if rows[0].New != nil {
		proposal, msg, e := s.editNew(rows, NewBudgetRevision{Version: s.Version, KeepFood: p.keepFood, Edits: []BudgetEdit{{Category: target.Category, Start: target.Start, Yen: &limit}}})
		if e != nil {
			return Reply{}, e
		}
		out, _, e := s.revisionImpact(rows, proposal, msg, p.keepFood, &opts)
		return out, e
	}
	changes := []Change{{ID: id, Limit: &limit}}
	for _, d := range rows {
		if d.ID != id {
			amount := d.After
			changes = append(changes, Change{ID: d.ID, Limit: &amount})
		}
	}
	comparison, e := s.compareWith(trial, changes)
	if e != nil {
		return Reply{}, e
	}
	if rows[0].Hold != nil {
		// 配分と総額を同時に変更した費目にも差分は一つだけ残す。
		diffs := []Difference{rows[0]}
		for _, d := range comparison.Differences {
			if d.ID != rows[0].ID {
				diffs = append(diffs, d)
			}
		}
		comparison.Differences = diffs
		comparison.Impact.Payments = trial.changedPayments(comparison.Differences)
	}
	if len(comparison.Differences) == 0 {
		r.DraftChoices = p.roomChoices()
		r.Text += "現在の予算がすでに上限と一致しています。"
		return r, nil
	}
	if item.Daily != nil {
		daily := *item.Daily
		daily.Offset = nil
		comparison.Daily = &daily
	}
	proposal := Proposal{Input: Preview{Version: s.Version, Changes: changes}, Result: comparison}
	out, _, e := s.compareProposalFunding(Reply{Version: s.Version, LocalPreview: true, Proposals: []Proposal{proposal}}, opts, 0, 1)
	if e == nil {
		out.Text = fmt.Sprintf("%sの利用済み%d円と残額の上限%d円を含む予算%d円の案です。", target.Category, room.Spent, room.Maximum, limit) + out.Text
	}
	return out, e
}

// 通常の変更案は直前の差分だけを参照する。新規案は専用の照会で扱う。
func (p *fundingSelection) useProposalRoom(previous []string, wait *newClarification) bool {
	if p.timedRoom() {
		return len(p.roomHistory(previous)) > 0
	}
	if wait != nil {
		return false
	}
	if !draftAvailable(p) {
		return false
	}
	history := p.roomHistory(previous)
	var item historyItem
	if len(history) == 0 || json.Unmarshal([]byte(history[len(history)-1]), &item) != nil || item.Card != nil || len(item.Alternatives) == 0 {
		return false
	}
	for _, rows := range item.Alternatives {
		if len(rows) == 0 || rows[0].New != nil {
			return false
		}
	}
	return true
}
