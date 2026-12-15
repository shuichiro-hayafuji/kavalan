package consult

import (
	"encoding/json"
	"regexp"
	"slices"
)

// ProposalFunding は比較対象の予算案を1件に絞った後、同じ仮定で両案の不足を計算する。
type ProposalFunding struct {
	Version string
	Delays  []IncomeDelay
}

var timingQuestion = regexp.MustCompile(`^(?:(この案|その案|変更案|[0-9]+案目)(?:だと|で|なら)[、 ]*)?(?:追加で[、 ]*)?(` + availabilityDate + `)の([^、。?？ ]{1,40}?)(?:が入らなかったら|が入らない場合|を除くと|を除いて|を除外|が(` + availabilityDate + `)に遅れたら|を(` + availabilityDate + `)に延期|(を元に戻す))(?:[、 ]*(?:再計算|副業(?:は|が)?(?:いつまでにいくら|いつ|いくら)必要(?:ですか)?))?$`)

func (s Snapshot) incomeFollow(raw string, previous []string, pending *fundingSelection) ([]IncomeDelay, string, string, bool) {
	if raw == "入金の仮定を解除" && pending != nil && len(pending.delays) > 0 {
		return nil, "", "この案", true
	}
	m := timingQuestion.FindStringSubmatch(raw)
	if m == nil || len(previous) == 0 {
		return nil, "", "", false
	}
	var item historyItem
	if json.Unmarshal([]byte(previous[len(previous)-1]), &item) != nil || len(item.Alternatives) == 0 {
		return nil, "", "", false
	}
	plan := m[1]
	if plan == "" {
		plan = "この案"
	}
	day := s.availableDay(m[2])
	rows := s.estimatedIncome(day, day, m[3])
	if day == "" || len(rows) != 1 {
		return nil, "見込み入金を1件に絞れません。登録済みの入金予定日と費目を確認してください。同日の同じ費目が複数あれば、資金繰りの試算から選べます。", plan, true
	}
	d := IncomeDelay{FactID: rows[0].ID, Exclude: true}
	if m[4]+m[5] != "" {
		d.Date = s.availableDay(m[4] + m[5])
		if d.Date <= day {
			return nil, "延期先は元の入金日より後で、予測期間内の日を指定してください。", plan, true
		}
		d.Exclude = false
	}
	var delays []IncomeDelay
	if pending != nil {
		for _, old := range pending.delays {
			if old.FactID != d.FactID {
				delays = append(delays, old)
			}
		}
	}
	if m[6] == "" {
		delays = append(delays, d)
	}
	return delays, "", plan, true
}

func (s Snapshot) fundingStep(r Reply, q ProposalFunding, previous []string, pending *fundingSelection) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	opts := fundingSelection{}
	if q.Delays == nil || len(r.Funding) > 0 || len(r.Proposals) > 1 {
		return Reply{}, ErrStep
	}
	if len(r.Proposals) == 0 {
		previous = pending.roomHistory(previous)
		var item historyItem
		if len(previous) == 0 || json.Unmarshal([]byte(previous[len(previous)-1]), &item) != nil || len(item.Alternatives) != 1 || len(item.Alternatives[0]) == 0 {
			return Reply{}, ErrStep
		}
		p, e := s.previousProposal(item.Alternatives[0], item.Daily)
		if e != nil {
			return Reply{}, e
		}
		r.Proposals = []Proposal{p}
		if pending != nil {
			opts = *pending
		}
	}
	if len(r.Proposals[0].Result.Differences) == 0 || opts.waitingDate {
		return Reply{}, ErrStep
	}
	opts.delays = slices.Clone(q.Delays)
	opts.exclude = false
	opts.distinct = false
	r.Sources = nil
	out, _, err := s.compareProposalFunding(r, opts, 0, 1)
	return out, err
}
