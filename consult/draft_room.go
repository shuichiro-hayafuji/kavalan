package consult

import (
	"fmt"
	"regexp"
	"strings"
)

// DraftRoomRequest は直前の未保存案の一つの期間と費目を指定する。
type DraftRoomRequest struct{ Version, Category, Start string }

func draftAvailable(p *fundingSelection) bool {
	return p == nil || len(p.delays) == 0 && p.trial == nil && p.shift == nil && !p.waitingDate
}

func (r *Reply) draftChoices(s Snapshot) {
	if len(r.Proposals) != 1 || r.CardPrompt != "" || r.PairPrompt != "" || len(r.SpendingChoices) > 0 || len(r.DraftChoices) > 0 {
		return
	}
	if !draftAvailable(r.pendingFunding) && (!r.pendingFunding.timedRoom() || len(r.Funding) != 1) {
		return
	}
	rows := r.Proposals[0].Result.Differences
	if len(rows) == 0 {
		return
	}
	if rows[0].New == nil {
		if rows[0].Hold != nil {
			trial, e := s.prepareProposal(rows)
			if e != nil {
				return
			}
			s = trial
		}
		for _, category := range []string{"交際費", "日用品", "食費"} {
			if s.hasRoomBudget(category, rows) {
				question := "この案で" + category + "の上限は？"
				if category == "食費" {
					question = "この案で食費の日額は？"
				}
				r.DraftChoices = append(r.DraftChoices, question)
			}
		}
		return
	}
	for _, d := range rows {
		if d.New == nil {
			return
		}
	}
	for _, d := range rows {
		if d.Category != "交際費" && d.Category != "日用品" && !(d.Category == "食費" && (d.New.Mode == "daily" || d.New.Mode == "rate")) {
			continue
		}
		name := d.Category
		for _, other := range rows {
			if d.Category == other.Category && d.Start != other.Start {
				name = d.Start + "の" + name
				break
			}
		}
		suffix := "の上限は？"
		if d.Category == "食費" {
			suffix = "の日額は？"
		}
		r.DraftChoices = append(r.DraftChoices, "この案で"+name+suffix)
	}
}

func (s Snapshot) hasRoomBudget(category string, rows []Difference) bool {
	for _, b := range s.Budgets {
		if b.Category != category || b.Start > s.End || b.End < s.since() || b.Mode != "daily" && (category == "食費" || b.Mode != "dated" && b.Mode != "hold") {
			continue
		}
		for _, d := range rows {
			if b.Start <= d.End && d.Start <= b.End {
				return true
			}
		}
	}
	return false
}

var draftQuestion = regexp.MustCompile(`^(?:この案で|この案なら|この案だと)?(?:([0-9]{4}-[0-9]{2}-[0-9]{2})の)?(交際費|日用品)(?:の上限は|はいくらまで使える|はいくらまでなら副業不要)$`)

func (s Snapshot) askDraftRoom(question string, previous []string, wait *newClarification, p *fundingSelection) (Reply, bool, error) {
	raw := strings.TrimRight(strings.TrimSpace(narrowNumbers(question)), "？?。")
	if q, ok := draftTarget(keepFoodPrefix.ReplaceAllString(raw, "")); ok && p.useProposalRoom(previous, wait) {
		q.Version = s.Version
		r, e := s.timedDraftRoom(q, previous, p, keepFoodPrefix.MatchString(raw) || wait != nil && wait.keepFood)
		return r, true, e
	}
	rows := lastNew(previous)
	if wait != nil {
		rows = wait.rows
	}
	if len(rows) == 0 {
		return Reply{}, false, nil
	}
	input := keepFoodPrefix.ReplaceAllString(raw, "")
	for _, d := range rows {
		if input == "この案で"+d.Start+"の"+narrowNumbers(d.Category)+"の上限は" {
			r, e := s.draftRoom(rows, DraftRoomRequest{s.Version, d.Category, d.Start}, p, keepFoodPrefix.MatchString(raw) || wait != nil && wait.keepFood)
			return r, true, e
		}
	}
	q, ok := draftTarget(input)
	if !ok {
		return Reply{}, false, nil
	}
	q.Version = s.Version
	r, e := s.draftRoom(rows, q, p, keepFoodPrefix.MatchString(raw) || wait != nil && wait.keepFood)
	return r, true, e
}

func (s Snapshot) draftRoom(rows []Difference, q DraftRoomRequest, p *fundingSelection, keep bool) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if len(rows) == 0 || q.Category == "" {
		return Reply{}, ErrChange
	}
	r := Reply{Version: s.Version, LocalPreview: true, pendingFunding: p}
	if !draftAvailable(p) {
		r.Text = "仮の入金やカード払いを含む相談中です。先にその条件を解除してから上限を確認してください。"
		return r, nil
	}
	keep = keep || p != nil && p.keepFood
	r.newWait = &newClarification{rows: rows, keepFood: keep}
	var d Difference
	for _, row := range rows {
		if row.New == nil {
			return Reply{}, ErrChange
		}
		if row.Category == q.Category && (q.Start == "" || row.Start == q.Start) {
			if d.ID != "" {
				r.Text = "同じ費目の期間が複数あります。開始日を指定してください。"
				for _, v := range rows {
					if v.Category == q.Category {
						r.DraftChoices = append(r.DraftChoices, "この案で"+v.Start+"の"+v.Category+"の上限は？")
					}
				}
				return r, nil
			}
			d = row
		}
	}
	if d.ID == "" {
		r.Text = "直前の新規案に該当する費目と期間がありません。費目と開始日を確認してください。"
		return r, nil
	}
	trial, e := s.prepareProposal(rows)
	if e != nil {
		return Reply{}, e
	}
	fixed := []string{}
	for i, row := range rows {
		trial.Budgets[len(s.Budgets)+i].Limit = row.After
		if row.ID != d.ID {
			fixed = append(fixed, fmt.Sprintf("%s（%sから）%d円", row.Category, row.Start, row.After))
		}
	}
	room, e := trial.SpendingLimit(RoomRequest{s.Version, d.ID})
	if e != nil {
		return Reply{}, e
	}
	room.Draft = true
	r.Rooms = []SpendingRoom{room}
	r.Text = "未保存の案で" + d.Category + "だけを変えた場合の上限です。"
	if len(fixed) > 0 {
		r.Text += "固定した予算は" + strings.Join(fixed, "、") + "です。費目ごとの上限は合算できません。"
	}
	r.Sources = []Source{source("未保存の予算案", d.Category+" ・ "+sourcePeriod(d.Start, d.End), "ほかの費目と登録済みの入出金を維持し、"+room.Through+"までの日末残高を確認。")}
	if d.Category == "食費" {
		r.describeFood(trial, true, rows)
		return r, nil
	}
	if d.New.Mode == "rate" {
		r.Text += "上限は期間総額です。変更する場合は日額を指定してください。"
		return r, nil
	}
	r.roomID = d.ID
	if room.Feasible && room.Maximum <= 999999999 {
		choice := "この上限で試算して"
		if room.WithoutIncome != nil {
			choice = "見込み入金を含む上限で試算して"
		}
		r.DraftChoices = append(r.DraftChoices, choice)
	}
	if alt := room.WithoutIncome; alt != nil && alt.Feasible && alt.Maximum <= 999999999 {
		r.DraftChoices = append(r.DraftChoices, "見込み入金を除いた上限で試算して")
	}
	return r, nil
}

func (s Snapshot) previewSelectedRoom(id, mode string, wait *newClarification, p *fundingSelection) (Reply, error) {
	if p != nil && p.roomBasis != "" {
		return s.timedLimitProposal(id, mode, p)
	}
	if wait == nil || id == "" {
		return s.previewRoom(id, mode)
	}
	for _, d := range wait.rows {
		if d.ID != id {
			continue
		}
		r, e := s.draftRoom(wait.rows, DraftRoomRequest{s.Version, d.Category, d.Start}, p, wait.keepFood)
		if e != nil || r.roomID == "" {
			return r, e
		}
		room := r.Rooms[0]
		limit := room.RoomLimit
		if mode == "" && room.WithoutIncome != nil {
			r.Text += "見込み入金を含む場合と除く場合のどちらで試算しますか？"
			return r, nil
		}
		opts := fundingSelection{}
		if p != nil {
			opts = *p
		}
		opts.exclude = mode == "exclude"
		if opts.exclude {
			if room.WithoutIncome == nil || !room.WithoutIncome.Feasible {
				r.Text += "見込み入金を除いた上限はありません。"
				return r, nil
			}
			limit = *room.WithoutIncome
		}
		if !limit.Feasible || limit.Maximum > 999999999 {
			return r, nil
		}
		proposal, msg, e := s.editNew(wait.rows, NewBudgetRevision{Version: s.Version, KeepFood: wait.keepFood, Edits: []BudgetEdit{{Category: d.Category, Start: d.Start, Yen: &limit.Maximum}}})
		if e != nil {
			return Reply{}, e
		}
		revised, _, e := s.revisionImpact(wait.rows, proposal, msg, wait.keepFood, &opts)
		return revised, e
	}
	return Reply{}, ErrChange
}
