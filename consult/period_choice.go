package consult

import (
	"fmt"
	"regexp"
	"strings"
)

// 6期間に各5費目をまとめて設定できる。
const maxNewRows = 30

type RepeatedBudgetRow struct {
	Category, Mode string
	Yen            *int64
}
type ChooseBudgetPeriods struct {
	Version string
	Rows    []RepeatedBudgetRow
}

type periodChoice struct {
	rows  []RepeatedBudgetRow
	slots []BudgetSlot
}

// 本人が選べる候補を、照会済みの全費目で共通する未設定期間に絞る。
func (s Snapshot) choosePeriods(q ChooseBudgetPeriods, queried map[string]bool, r Reply) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if len(q.Rows) == 0 || len(q.Rows) > 5 || len(r.Proposals)+len(r.Rooms)+len(r.Advice)+len(r.Funding) > 0 {
		return Reply{}, ErrStep
	}
	seen := map[string]bool{}
	counts := map[BudgetSlot]int{}
	var candidates []BudgetSlot
	for _, row := range q.Rows {
		if seen[row.Category] || !queried[row.Category] || row.Yen == nil || *row.Yen < 0 || *row.Yen > 999999999 {
			return Reply{}, ErrChange
		}
		switch row.Mode {
		case "rate", "daily", "dated", "hold":
		default:
			return Reply{}, ErrChange
		}
		seen[row.Category] = true
		slots, err := s.slots(Query{Start: s.since(), End: s.End, Category: row.Category})
		if err != nil {
			return Reply{}, err
		}
		for _, slot := range slots {
			counts[slot]++
			if counts[slot] == len(q.Rows) {
				candidates = append(candidates, slot)
			}
		}
	}
	if len(candidates) == 0 {
		r.Text = "全費目に共通する未設定期間がありません。費目を分けて確認してください。"
		return r, nil
	}
	c := &periodChoice{q.Rows, candidates}
	return c.prompt(r), nil
}

func (c *periodChoice) allLabel() string {
	return fmt.Sprintf("候補の全%d期間で試算", len(c.slots))
}
func slotLabel(slot BudgetSlot) string { return slot.Start + " 〜 " + slot.End }
func (c *periodChoice) prompt(r Reply) Reply {
	var terms []string
	for _, row := range c.rows {
		unit := map[string]string{"rate": "1日", "daily": "各期間の総額", "dated": "各期間の初日に一括", "hold": "各期間の初日に確保する予算として"}[row.Mode]
		terms = append(terms, fmt.Sprintf("%sは%s%d円", row.Category, unit, *row.Yen))
	}
	first := c.slots[0].Start
	r.Text = fmt.Sprintf("共通の未設定期間が%d件あります。最初の候補は%s年%s月%s日からです。\n%sで試算します。対象を選ぶか、開始日を「、」で区切って指定してください。まだ予算には反映していません。", len(c.slots), first[:4], first[5:7], first[8:], strings.Join(terms, "、"))
	r.periods = c
	if len(c.slots) > 1 && len(c.slots)*len(c.rows) <= maxNewRows {
		r.DraftChoices = append(r.DraftChoices, c.allLabel())
	}
	for _, slot := range c.slots {
		r.DraftChoices = append(r.DraftChoices, slotLabel(slot))
	}
	return r
}

var periodDate = regexp.MustCompile(`^(?:([0-9]{4})年)?([0-9]{1,2})月([0-9]{1,2})日(?:から|だけ)?$`)
var periodISO = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(?:から|だけ)?$`)

func (c *periodChoice) selectPeriods(q string) ([]BudgetSlot, bool) {
	if q == c.allLabel() || q == "全部" || q == "全期間" || q == "すべて" || q == "全部で試算" {
		return c.slots, true
	}
	for _, slot := range c.slots {
		if q == slotLabel(slot) {
			return []BudgetSlot{slot}, true
		}
	}
	var selected []BudgetSlot
	for i, part := range strings.Split(q, "、") {
		part = strings.TrimSpace(part)
		m := periodDate.FindStringSubmatch(part)
		if m == nil && !periodISO.MatchString(part) {
			return nil, i > 0
		}
		var matches []BudgetSlot
		for _, slot := range c.slots {
			date := slot.Start
			if m != nil {
				if m[1] != "" && m[1] != date[:4] || strings.TrimLeft(m[2], "0") != strings.TrimLeft(date[5:7], "0") || strings.TrimLeft(m[3], "0") != strings.TrimLeft(date[8:], "0") {
					continue
				}
			} else if date != part[:10] {
				continue
			}
			matches = append(matches, slot)
		}
		if len(matches) != 1 {
			return nil, true
		}
		for _, old := range selected {
			if old == matches[0] {
				return nil, true
			}
		}
		selected = append(selected, matches[0])
	}
	return selected, true
}

func (s Snapshot) applyPeriods(c *periodChoice, question string) (Reply, bool, error) {
	if c == nil {
		return Reply{}, false, nil
	}
	selected, ok := c.selectPeriods(strings.TrimRight(strings.TrimSpace(narrowNumbers(question)), "。?？"))
	if !ok {
		return Reply{}, false, nil
	}
	r := Reply{Version: s.Version, LocalPreview: true}
	if len(selected) == 0 || len(selected)*len(c.rows) > maxNewRows {
		r = c.prompt(r)
		r.Text = "選んだ期間を確認できません。候補から重複なく30行以内で選んでください。\n" + r.Text
		return r, true, nil
	}
	input := NewBudgetPreview{Version: s.Version}
	for _, slot := range selected {
		for _, row := range c.rows {
			d := NewBudgetRow{Category: row.Category, Start: slot.Start, Mode: row.Mode, Yen: row.Yen}
			if d.Mode == "dated" {
				d.Payment = slot.Start
			}
			input.Rows = append(input.Rows, d)
		}
	}
	p, err := s.newBudget(input)
	if err != nil {
		return Reply{}, true, err
	}
	r.Sources = []Source{newBudgetSource(p)}
	r.Proposals = []Proposal{p}
	r.Text = fmt.Sprintf("選択した%d期間に各%d費目を追加する試算です。日額は各期間の日数で計算します。まだ反映していません。", len(selected), len(c.rows))
	return r, true, nil
}
