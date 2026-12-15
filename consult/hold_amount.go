package consult

import (
	"encoding/json"
	"fmt"
	"regexp"
)

var allocationAmount = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 ]*(予算総額|総額|残り|残額)?(?:を|は)?(` + cardYen + `)円?(?:なら|で|にして|で試算して)?$`)

func (s Snapshot) followHoldAmount(raw string, history []string, waiting []Difference, pending *fundingSelection) (Reply, bool, error) {
	m := allocationAmount.FindStringSubmatch(narrowNumbers(raw))
	if m == nil || pending != nil && (pending.waitingDate || pending.shift != nil || pending.roomBasis != "" || pending.choiceKind != "") {
		return Reply{}, false, nil
	}
	rows := waiting
	if len(rows) == 0 && len(history) > 0 {
		var last historyItem
		if json.Unmarshal([]byte(history[len(history)-1]), &last) == nil && len(last.Alternatives) == 1 {
			rows = last.Alternatives[0]
		}
	}
	if len(rows) == 0 || rows[0].Hold == nil {
		return Reply{}, false, nil
	}
	d := rows[0]
	h := *d.Hold
	spent := d.After - h.Remaining
	amount := cardAmount(m[2])
	r := Reply{Version: s.Version, holdLocal: true, LocalPreview: true, holdWait: rows, pendingFunding: pending}
	label := sourcePeriod(d.Start, d.End) + "の" + d.Category
	if m[1] == "" && (spent > 0 || len(rows) > 1) {
		r.Text = fmt.Sprintf("%sは%d円使用済みです。この費目の総額と残額のどちらを変更しますか？ 他の費目は直前の案を維持します。", label, spent)
		r.DraftChoices = []string{fmt.Sprintf("総額%d円", amount), fmt.Sprintf("残額%d円", amount)}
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
	h.Remaining = amount - spent
	d.Hold = &h
	updated := append([]Difference(nil), rows...)
	updated[0] = d
	p, e := s.previousProposal(updated, nil)
	if e != nil {
		return Reply{}, true, e
	}
	r.holdWait = nil
	r.Proposals = []Proposal{p}
	r.Sources = []Source{source("予算残の配分", label, "購入・引落の記録と直前の配分方法を維持して再計算しました。")}
	msg := fmt.Sprintf("%sを総額%d円で試算しました。使用済みは%d円、残額は%d円です。", label, amount, spent, h.Remaining)
	switch h.Mode {
	case "daily":
		a, b, _ := dates(h.Date, d.End)
		msg += "日割りでは" + dailySummary(dailyRates(a, b, h.Remaining)) + "です。"
	case "dated":
		msg += h.Payment + "に一括で計上します。"
	case "unknown":
		msg += "未配分の残額は計算外です。"
	default:
		msg += h.Date + "に残額を確保します。"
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
