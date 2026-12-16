package consult

import "strings"

// 費目ごとに独立した指定を受け付ける。手数料の直前の読点は同じ指定に含める。
func (s Snapshot) groupCardInput(raw string, pending *fundingSelection) (*cardShift, string, string) {
	var clauses []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == '、' || r == '。' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if len(clauses) > 0 && strings.HasPrefix(part, "手数料") {
			clauses[len(clauses)-1] += "、" + part
		} else if part != "" {
			clauses = append(clauses, part)
		}
	}
	if len(clauses) > 1 {
		first, plan := s.cardInput(clauses[0], nil)
		if first != nil {
			for _, clause := range clauses[1:] {
				next, p := s.cardInput(clause, nil)
				if next == nil || p != "" && p != plan {
					return nil, "", ""
				}
				first.others = append(first.others, *next)
			}
			return first, plan, ""
		}
	}
	if pending == nil || pending.shift == nil {
		return nil, "", ""
	}
	original := pending.shift
	if rest, ok := strings.CutPrefix(raw, "追加で"); ok {
		if next, plan := s.cardInput(strings.TrimLeft(rest, "、 "), nil); next != nil && plan == "" {
			c := original.clone()
			for _, part := range c.parts() {
				if part.category == next.category {
					return nil, "", part.category + "はすでに指定されています。変更する項目を指定してください。"
				}
			}
			c.others = append(c.others, *next)
			return &c, "この案", ""
		}
	}
	if len(original.others) == 0 {
		return nil, "", ""
	}
	c := original.clone()
	names := []string{}
	for i, part := range c.parts() {
		if raw == part.category+"のカード払いを解除" {
			if i == 0 {
				next := c.others[0]
				next.others = c.others[1:]
				return &next, "この案", ""
			}
			c.others = append(c.others[:i-1], c.others[i:]...)
			return &c, "この案", ""
		}
		names = append(names, part.category)
		if !strings.HasPrefix(raw, part.category) {
			continue
		}
		edit := strings.TrimSpace(strings.TrimPrefix(raw, part.category))
		edit = strings.TrimPrefix(edit, "の")
		if replacement, _ := s.cardInput(raw, nil); replacement != nil && replacement.category == part.category {
			replacement.others = part.others
			*part = *replacement
			return &c, "この案", ""
		}
		if updated, _ := s.cardInput(edit, &fundingSelection{shift: part}); updated != nil && updated.category == part.category {
			*part = *updated
			return &c, "この案", ""
		}
	}
	if pending.waitingDate && availabilityFollow.MatchString(raw) {
		return nil, "", ""
	}
	if cardValueEdit.MatchString(raw) || cardDayEdit.MatchString(raw) || availabilityFollow.MatchString(raw) || cardAnswer.MatchString(raw) || raw == "手数料なし" || raw == "手数料をなしにして" {
		return nil, "", "どの費目の条件を変更しますか？ " + strings.Join(names, "、") + "から選び、費目と金額、手数料、引落日のうち変更する項目を指定してください。"
	}
	return nil, "", ""
}
