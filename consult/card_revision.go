package consult

import (
	"regexp"
	"strings"
)

const cardSuffix = `(?:に変更|にして|にすると|にしたら|なら|だと|でお願い|で)?$`

var cardValueEdit = regexp.MustCompile(`^(?:では|じゃあ)?[、 ]*(?:カード払いの|カードの)?(カード払い|カード分|振替額|金額|手数料)?(?:だけ)?(?:は|を)?(` + cardYen + `)円` + cardSuffix)
var cardDayEdit = regexp.MustCompile(`^(?:カード払いの|カードの|カード)?(?:引落日|引き落とし日|引落|引き落とし)(?:だけ)?(?:は|を)?(` + availabilityDate + `)` + cardSuffix)

// 候補値はスレッド内にのみ保持する。選択肢と処理の対応はアプリで固定する。
func (p *fundingSelection) revisionInput(raw string) (string, string, string) {
	if p == nil || p.shift == nil {
		return raw, "", ""
	}
	if p.choiceValue != "" {
		switch raw {
		case "カードの引落日", "引落日", "カード":
			if p.choiceKind == "date" {
				raw = "引落日は" + p.choiceValue
			}
		case "副業の最短入金日", "最短入金日", "副業", "入金日":
			if p.choiceKind == "date" {
				raw = "副業の最短入金日は" + p.choiceValue
			}
		case "カード払いの金額", "金額", "振替額":
			if p.choiceKind == "yen" {
				raw = "金額は" + p.choiceValue
			}
		case "手数料":
			if p.choiceKind == "yen" {
				raw = "手数料は" + p.choiceValue
			}
		case "変更しない":
			return "副業はいくら必要", "", ""
		}
	}
	if p.waitingDate {
		if d := availabilityFollow.FindStringSubmatch(raw); d != nil {
			return "副業の最短入金日は" + d[1], "", ""
		}
		return raw, "", ""
	}
	if d := availabilityFollow.FindStringSubmatch(raw); d != nil && p.shift.payment != "" {
		if p.available != "" {
			return "副業はいくら必要", "date", d[1]
		}
		return "引落日は" + d[1], "", ""
	}
	if m := cardValueEdit.FindStringSubmatch(raw); m != nil && m[1] == "" && p.shift.amount > 0 && !strings.Contains(raw, "カード") {
		return "副業はいくら必要", "yen", m[2] + "円"
	}
	return raw, "", ""
}

func (s Snapshot) revisedCard(raw string, c cardShift) *cardShift {
	if d := cardDayEdit.FindStringSubmatch(raw); d != nil {
		c.payment = s.availableDay(d[1])
		if c.month != "" && c.payment != "" && !strings.HasPrefix(c.payment, c.month) && strings.Contains(raw, "変更") {
			c.month = ""
		}
		return &c
	}
	if m := cardValueEdit.FindStringSubmatch(raw); m != nil {
		if m[1] == "手数料" {
			c.fee = cardAmount(m[2])
		} else {
			c.amount = cardAmount(m[2])
		}
		return &c
	}
	if raw == "手数料なし" || raw == "手数料をなしにして" {
		c.fee = 0
		return &c
	}
	return nil
}
