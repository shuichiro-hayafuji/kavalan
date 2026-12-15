package consult

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type holdSelection struct {
	rows  []Difference
	focus string
}

var allocationAmount = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 ]*(予算総額|総額|残り|残額)?(?:を|は)?(` + cardYen + `)円?(?:なら|で|にして|で試算して)?$`)

func (s Snapshot) followHoldAmount(raw string, history []string, waiting *holdSelection, pending *fundingSelection) (Reply, bool, error) {
	if pending != nil && (pending.waitingDate || pending.shift != nil || pending.roomBasis != "" || pending.choiceKind != "") {
		return Reply{}, false, nil
	}
	var rows []Difference
	if waiting != nil {
		rows = waiting.rows
	}
	if len(rows) == 0 && len(history) > 0 {
		var last historyItem
		if json.Unmarshal([]byte(history[len(history)-1]), &last) == nil && len(last.Alternatives) == 1 {
			rows = last.Alternatives[0]
		}
	}
	if len(rows) == 0 || rows[0].Hold == nil {
		return Reply{}, false, nil
	}
	var focus string
	if waiting != nil {
		focus = waiting.focus
	}
	m, candidates := allocationTargets(raw, rows, focus)
	if len(candidates) == 0 {
		return Reply{}, false, nil
	}
	amount := cardAmount(m[2])
	r := Reply{Version: s.Version, holdLocal: true, LocalPreview: true, holdWait: &holdSelection{rows: rows}, pendingFunding: pending}
	if len(candidates) > 1 {
		r.Text = "どの期間のどの費目を変更しますか？ ほかの予算は直前の案を維持します。"
		for _, i := range candidates {
			d := rows[i]
			r.DraftChoices = append(r.DraftChoices, fmt.Sprintf("%sからの%sを%s%d円", d.Start, d.Category, m[1], amount))
		}
		return r, true, nil
	}
	idx := candidates[0]
	d := rows[idx]
	r.holdWait.focus = d.ID
	trial, e := s.prepareProposal(rows)
	if e != nil {
		return Reply{}, true, e
	}
	var target Budget
	for _, b := range trial.Budgets {
		if b.ID == d.ID {
			target = b
			break
		}
	}
	if target.ID == "" {
		return Reply{}, true, ErrStale
	}
	spent := target.Spent
	label := sourcePeriod(d.Start, d.End) + "の" + d.Category
	if m[1] == "" && spent > 0 {
		r.Text = fmt.Sprintf("%sは%d円使用済みです。総額と残額のどちらを変更しますか？", label, spent)
		prefix := ""
		if len(rows) > 1 {
			prefix = d.Start + "からの" + d.Category + "を"
		}
		r.DraftChoices = []string{fmt.Sprintf("%s総額%d円", prefix, amount), fmt.Sprintf("%s残額%d円", prefix, amount)}
		return r, true, nil
	}
	if m[1] == "残り" || m[1] == "残額" {
		amount += spent
	}
	if amount < spent || amount > 999999999 {
		r.Text = fmt.Sprintf("%sの総額は使用済みの%d円以上、999999999円以下で指定してください。", label, spent)
		return r, true, nil
	}
	d.After, d.Delta = amount, amount-d.Before
	remaining := amount - spent
	if d.Hold != nil {
		h := *d.Hold
		h.Remaining = remaining
		d.Hold = &h
	}
	updated := append([]Difference(nil), rows...)
	updated[idx] = d
	p, e := s.previousProposal(updated, nil)
	if e != nil {
		return Reply{}, true, e
	}
	r.holdWait = nil
	r.Proposals = []Proposal{p}
	r.Sources = []Source{source("予算残の配分", label, "購入・引落の記録と直前の配分方法を維持して再計算しました。")}
	msg := fmt.Sprintf("%sを総額%d円で試算しました。使用済みは%d円、残額は%d円です。", label, amount, spent, remaining)
	switch target.Mode {
	case "daily":
		a, b, _ := dates(max(s.since(), d.Start), d.End)
		msg += "日割りでは" + dailySummary(dailyRates(a, b, remaining)) + "です。"
	case "dated":
		msg += target.Payment + "に一括で計上します。"
	case "unknown":
		msg += "未配分の残額は計算外です。"
	default:
		msg += max(s.since(), d.Start) + "に残額を確保します。"
	}
	if pending != nil {
		r, _, e = s.compareProposalFunding(r, *pending, 0, 1)
		if e != nil || len(r.Proposals) == 0 {
			return r, true, e
		}
	}
	r.Text = msg + "まだ反映していません。" + r.Text
	return r, true, nil
}

// 費目名は利用者が登録した表記で照合し、同名の別期間も候補に残す。
func allocationTargets(raw string, rows []Difference, focus string) ([]string, []int) {
	raw = narrowNumbers(raw)
	m := allocationAmount.FindStringSubmatch(raw)
	var candidates []int
	unnamed := m != nil
	for i, row := range rows {
		if unnamed {
			if focus != "" && row.ID != focus {
				continue
			}
			candidates = append(candidates, i)
			continue
		}
		for _, prefix := range []string{row.Start + "からの" + row.Category, row.Category} {
			tail, ok := strings.CutPrefix(raw, narrowNumbers(prefix))
			if !ok {
				continue
			}
			tail = strings.TrimPrefix(tail, "だけ")
			tail = strings.TrimPrefix(strings.TrimPrefix(tail, "を"), "は")
			if match := allocationAmount.FindStringSubmatch(strings.TrimPrefix(tail, "の")); match != nil {
				m = match
				candidates = append(candidates, i)
				break
			}
		}
	}
	return m, candidates
}
