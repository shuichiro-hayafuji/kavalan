package consult

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// 継続予定の利用額と決済額は別の集計。請求総額を足さず、割当分だけを追う。
type RecurringPeriod struct {
	Start, End                             string
	Used, Due, Earlier, Estimated, Pending int64
	Uses, Payments, Unresolved             int
}
type RecurringChange struct {
	categories                                      []string
	Current                                         RecurringPeriod
	Previous                                        *RecurringPeriod `json:",omitempty"`
	UsedDelta, DueDelta, EarlierDelta, PendingDelta int64            `json:",omitempty"`
	Missing                                         string           `json:",omitempty"`
	Changes                                         []RecurringCause `json:",omitempty"`
}
type RecurringCause struct {
	Category            string `json:"-"`
	Reason              string
	UsedDelta, DueDelta int64
}

func (s Snapshot) recurringQuery(q Query) (Selection, error) {
	if q.Start != q.End || s.Anchor < 1 || s.Anchor > 28 || q.Category != "" && strings.TrimSpace(q.Category) == "" {
		return Selection{}, ErrCandidate
	}
	day, _ := time.Parse(time.DateOnly, q.Start)
	start := clamped(month(day), s.Anchor)
	if day.Before(start) {
		start = start.AddDate(0, -1, 0)
	}
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	a, b := date(start), date(start.AddDate(0, 1, -1))
	change := &RecurringChange{Current: RecurringPeriod{Start: max(a, s.Start), End: min(b, s.End)}}
	result := Selection{Version: s.Version, Start: change.Current.Start, End: change.Current.End, Recurring: change}
	if q.Kind == "recurring_change" {
		prior := date(start.AddDate(0, -1, 0))
		if prior < s.Start || b > s.End {
			change.Missing = "前期と対象期の全日程が揃わないため、増減は比較できません。"
		} else {
			change.Previous = &RecurringPeriod{Start: prior, End: date(start.AddDate(0, 0, -1))}
			result.Start = prior
		}
	}
	schedule, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return Selection{}, err
	}
	paymentsFor := s.recurringPayments()
	byRule := map[string][]Allocation{}
	for _, l := range schedule.Lines {
		if l.Yen >= 0 || q.Category != "" && l.Category != q.Category {
			continue
		}
		id := l.Key[:len(l.Key)-8]
		byRule[id] = append(byRule[id], l)
	}
	for _, r := range s.Schedule.Rules {
		lines := byRule[r.ID]
		if len(lines) == 0 {
			continue
		}
		current, previous := &change.Current, change.Previous
		var used, due, pending [2]int64
		shifted := false
		for i, p := range []*RecurringPeriod{previous, current} {
			if p == nil {
				continue
			}
			u, d, unknown := p.Used, p.Due, p.Pending
			for _, l := range lines {
				if l.Use >= p.Start && l.Use <= p.End {
					if p.Used > math.MaxInt64+l.Yen {
						return Selection{}, ErrCandidate
					}
					p.Used -= l.Yen
					p.Uses++
				}
				use, _ := time.Parse(time.DateOnly, l.Use)
				expected := l.Use
				if r.Card != "" {
					expected = date(clamped(month(use).AddDate(0, r.MonthsLater, 0), r.PaymentDay))
				}
				payments := paymentsFor(l)
				for _, v := range payments {
					if !v.pending && (expected >= p.Start && expected <= p.End) != (v.date >= p.Start && v.date <= p.End) {
						shifted = true
					}
					if v.date < p.Start || v.date > p.End {
						continue
					}
					if v.pending {
						if p.Pending > math.MaxInt64-v.amount {
							return Selection{}, ErrCandidate
						}
						p.Pending += v.amount
						p.Unresolved++
						continue
					}
					if p.Due > math.MaxInt64-v.amount {
						return Selection{}, ErrCandidate
					}
					p.Due += v.amount
					p.Payments++
					if l.Use < p.Start {
						p.Earlier += v.amount
					}
					if v.estimated {
						p.Estimated += v.amount
					}
				}
			}
			used[i], due[i], pending[i] = p.Used-u, p.Due-d, p.Pending-unknown
		}
		if used[0] != 0 || used[1] != 0 || due[0] != 0 || due[1] != 0 || pending[0] != 0 || pending[1] != 0 {
			change.categories = append(change.categories, r.Category)
		}
		if previous == nil || used[0] == used[1] && due[0] == due[1] && pending[0] == pending[1] {
			continue
		}
		cause := RecurringCause{Category: r.Category, UsedDelta: used[1] - used[0], DueDelta: due[1] - due[0]}
		switch {
		case used[0] == used[1] && pending[0] != pending[1]:
			cause.Reason = "請求への算入が未確認の額が変化"
		case used[0] == used[1] && shifted:
			cause.Reason = "利用額は同じで決済日が通常の期間から移動"
		case used[0] == used[1]:
			cause.Reason = "利用額は同じで決済額が変化"
		case r.First >= current.Start && used[0] == 0:
			cause.Reason = "利用開始"
		case r.Last != "" && r.Last < current.Start && used[1] == 0:
			cause.Reason = "利用終了"
		case used[0] == 0 || used[1] == 0:
			cause.Reason = "利用の有無が変化"
		default:
			cause.Reason = "利用額が変化"
		}
		if shifted && used[0] != used[1] {
			cause.Reason += "、決済日も通常の期間から移動"
		}
		change.Changes = append(change.Changes, cause)
	}
	if p := change.Previous; p != nil {
		change.UsedDelta = change.Current.Used - p.Used
		change.DueDelta = change.Current.Due - p.Due
		change.EarlierDelta = change.Current.Earlier - p.Earlier
		change.PendingDelta = change.Current.Pending - p.Pending
	}
	return result, nil
}

func (c RecurringChange) Description() string {
	p := c.Current
	if p.Uses+p.Payments+p.Unresolved == 0 && (c.Previous == nil || c.Previous.Uses+c.Previous.Payments+c.Previous.Unresolved == 0) {
		return "該当する継続支出の記録はありません。" + c.Missing
	}
	text := fmt.Sprintf("%s〜%sの継続支出は利用%d円、決済%d円（うち見込み%d円、前期以前の利用分%d円）です。", p.Start, p.End, p.Used, p.Due, p.Estimated, p.Earlier)
	if p.Unresolved > 0 {
		text += fmt.Sprintf("請求への算入が未確認の%d円は決済額から除いています。", p.Pending)
	}
	if c.Previous != nil {
		text += fmt.Sprintf("前期比は利用%+d円、決済%+d円です。", c.UsedDelta, c.DueDelta)
		if c.PendingDelta != 0 {
			text += fmt.Sprintf("未確認額の変化は%+d円です。", c.PendingDelta)
		}
		for i, v := range c.Changes {
			if i == 8 {
				text += "ほかの変更もあります。"
				break
			}
			text += fmt.Sprintf("%s（利用%+d円、決済%+d円）。", v.Reason, v.UsedDelta, v.DueDelta)
		}
	}
	return text + c.Missing
}

type recurringPayment struct {
	date                         string
	amount                       int64
	estimated, pending, included bool
}

// カード請求の割当額と残りを別々に照合し、銀行明細と一致した場合はその日付を使う。
func (s Snapshot) recurringPayments() func(Allocation) []recurringPayment {
	facts := map[string]Fact{}
	for _, f := range s.Facts {
		facts[f.ID] = f
	}
	covered := map[string][]recurringPayment{}
	for _, bill := range s.Schedule.Bills {
		due, estimated := bill.Payment, !bill.Confirmed
		pending, included := false, false
		if f, ok := facts[s.linked["bill/"+bill.Card+"/"+bill.Payment[:7]]]; ok {
			due, estimated = f.Date, f.Confidence != "confirmed"
			pending, included = f.Confidence == "unknown", s.Evidence[f.ID].Included
		}
		for key, n := range bill.Included {
			if n > 0 {
				covered[key] = append(covered[key], recurringPayment{due, n, estimated, pending, included})
			}
		}
	}
	return func(l Allocation) []recurringPayment {
		payments := covered[l.Key]
		if l.Remaining < 0 {
			item := recurringPayment{l.Payment, -l.Remaining, true, l.Review, false}
			if f, ok := facts[s.linked["series/"+l.Key]]; ok {
				item.date = f.Date
				item.estimated = f.Confidence != "confirmed"
				item.pending = f.Confidence == "unknown"
				item.included = s.Evidence[f.ID].Included
			}
			payments = append(payments, item)
		}
		return payments
	}
}
