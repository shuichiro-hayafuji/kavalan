package consult

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var cardPartial = regexp.MustCompile(`^(?:(この案|その案|変更案|[0-9]+案目)で[、 ]*)?([^、 0-9]+?)(?:のうち|の一部|から)?(?:を)?(?:(` + cardYen + `)円を)?(?:カード払いにして[、 ]*)?(?:(翌月|来月)の?)?(?:(` + availabilityDate + `)の?)?カード(?:払い|引落|引き落とし)(?:に回すと|にしたら|にすると|に変更|にして|なら|にする)?(?:[、 ]*手数料(` + cardYen + `)円)?$`)
var cardAnswer = regexp.MustCompile(`^(?:(?:金額は)?(` + cardYen + `)円)?[、 ]*(?:(?:引落日|引き落とし日|引落|引き落とし)?(?:は)?(` + availabilityDate + `))?(?:[、 ]*手数料(` + cardYen + `)円)?(?:で|にして|でお願い)?$`)

// 入力途中の条件は複製して更新する。並行する回答やキャンセルで元の相談を変えない。
func (s Snapshot) cardInput(raw string, pending *fundingSelection) (*cardShift, string) {
	if m := cardPartial.FindStringSubmatch(raw); m != nil {
		c := cardShift{category: m[2], payment: s.availableDay(m[5]), amount: cardAmount(m[3]), fee: cardAmount(m[6])}
		if m[4] != "" {
			start, err := time.Parse(time.DateOnly, s.since())
			if err != nil {
				return nil, ""
			}
			c.month = start.AddDate(0, 0, 1-start.Day()).AddDate(0, 1, 0).Format("2006-01")
		}
		return &c, m[1]
	}
	if pending == nil || pending.shift == nil {
		return nil, ""
	}
	c := *pending.shift
	if edited := s.revisedCard(raw, c); edited != nil {
		return edited, "この案"
	}
	if c.payment != "" && c.amount > 0 {
		return nil, ""
	}
	m := cardAnswer.FindStringSubmatch(raw)
	if m == nil || (m[1] == "" && m[2] == "" && m[3] == "") {
		return nil, ""
	}
	if m[1] != "" {
		c.amount = cardAmount(m[1])
	}
	if m[2] != "" {
		c.payment = s.availableDay(m[2])
	}
	if m[3] != "" {
		c.fee = cardAmount(m[3])
	}
	return &c, "この案"
}

func (c *cardShift) clarify(b Budget, since, end string) string {
	last := max(b.Payment, since)
	if b.Mode == "daily" || b.Mode == "hold" {
		last = b.End
	} else if b.Mode != "dated" || b.Payment == "" {
		return "元の支払日が未定です。先に支払日を確認してください。"
	}
	remaining := b.Limit - b.Spent
	if remaining <= 0 {
		return "この費目は変更案の未使用額がないため、カード払いに回せません。"
	}
	if last >= end {
		return "元の支払いより後の引落日を選べるように、見通しの期間を延ばしてください。"
	}
	var missing []string
	if c.amount <= 0 || c.amount > remaining {
		c.amount = 0
		missing = append(missing, fmt.Sprintf("金額（1〜%d円）", remaining))
	}
	paid, err := time.Parse(time.DateOnly, last)
	if err != nil {
		return "元の支払日を確認してください。"
	}
	first := paid.AddDate(0, 0, 1).Format(time.DateOnly)
	if c.month != "" {
		start, err := time.Parse("2006-01", c.month)
		if err != nil {
			return "引落月を確認してください。"
		}
		first = max(first, start.Format(time.DateOnly))
		end = min(end, start.AddDate(0, 1, -1).Format(time.DateOnly))
		if first > end {
			return "翌月の引落日を試算できる範囲がありません。支払日と見通しの期間を確認してください。"
		}
	}
	if c.payment < first || c.payment > end {
		c.payment = ""
		hint := fmt.Sprintf("引落日（%s〜%s）", first, end)
		missing = append(missing, hint)
	}
	if len(missing) == 0 {
		return ""
	}
	return "今期の" + c.category + "をカード払いにする場合の" + strings.Join(missing, "と") + "を教えてください。"
}
