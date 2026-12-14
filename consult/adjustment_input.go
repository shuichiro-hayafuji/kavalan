package consult

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// 利用年月を含むキーで対象を固定する。翌月は現在の決済日を起点にする。
type adjustmentInput struct{ Version, Key, Text string }
type adjustmentDraft struct {
	Rule          *Series
	Before, After *Allocation
	Question      string
}

var adjustmentText = regexp.MustCompile(`^(?:(翌月|当月|[0-9]{4}年[0-9]{1,2}月)([0-9]{1,2})日(?:、` + amountPattern + `)?|` + amountPattern + `)(?:に変更|にして|にする|に)?。?$`)

func (s Snapshot) adjustment(q adjustmentInput) (adjustmentDraft, error) {
	if q.Version != s.Version {
		return adjustmentDraft{}, ErrStale
	}
	if q.Key == "" || len(q.Text) > 512 {
		return adjustmentDraft{}, ErrSchedule
	}
	ask := func(msg string) (adjustmentDraft, error) { return adjustmentDraft{Question: msg}, nil }
	plain := narrowNumbers(q.Text)
	if splitNumber.MatchString(plain) {
		return ask("数字の間に空白があります。金額や日付を確認してください。")
	}
	m := adjustmentText.FindStringSubmatch(strings.NewReplacer(" ", "", "　", "").Replace(plain))
	if m == nil {
		return ask("「翌月15日」「5200円」「翌月15日、5200円」のように変更後の入出金日や総額を指定してください。")
	}
	var amount int64
	if raw := m[3] + m[4]; raw != "" {
		amount = recurringAmount(raw)
		if amount == 0 {
			return ask("変更後の総額を確認してください。")
		}
	}
	return s.adjustOne(q.Key, m[1], m[2], amount)
}

// amount は正の総額。説明文で金額を省略した場合に限りゼロ。
func (s Snapshot) adjustOne(selected, target, day string, amount int64) (adjustmentDraft, error) {
	ask := func(msg string) (adjustmentDraft, error) { return adjustmentDraft{Question: msg}, nil }
	data := s.Schedule.clone()
	lookup := func() (*Allocation, error) {
		plan, e := BuildSchedule(s.Start, s.End, data.Rules, data.Bills)
		if e != nil {
			return nil, e
		}
		for _, l := range plan.Lines {
			if l.Key == selected {
				return &l, nil
			}
		}
		return nil, ErrSchedule
	}
	old, e := lookup()
	if e != nil {
		return adjustmentDraft{}, e
	}
	id := "series/" + selected
	if old.Payment < s.since() || old.Payment > s.End || s.linked[id] != "" || s.Evidence[id].Included {
		return ask("予測期間内の未照合の予定を選んでください。")
	}
	if old.Covered != 0 || old.Review {
		return ask("請求に含まれる金額をカード請求で確認してください。")
	}
	key := old.Use[:7]
	for i := range data.Rules {
		rule := &data.Rules[i]
		if rule.ID+"/"+key != selected {
			continue
		}
		if rule.Exceptions == nil {
			rule.Exceptions = map[string]Adjustment{}
		}
		change := rule.Exceptions[key]
		if target != "" {
			current, _ := time.Parse(time.DateOnly, old.Payment)

			switch target {
			case "当月":
				target = month(current).Format("2006年1月")
			case "翌月":
				target = month(current).AddDate(0, 1, 0).Format("2006年1月")
			}
			date, err := time.Parse("2006年1月2日", target+day+"日")
			if err != nil {
				return ask("指定した年月にその日はありません。入出金日を確認してください。")
			}
			payment := date.Format(time.DateOnly)
			if payment != old.Payment {
				change.Payment = payment
			}
			if payment < old.Use || payment < s.since() || payment > s.End {
				return ask(fmt.Sprintf("利用日以降で予測期間内の日付（%s〜%s）を指定してください。", max(old.Use, s.since()), s.End))
			}
		}
		if amount != 0 {
			value := amount
			if old.Yen < 0 {
				value = -value
			}
			if old.Yen != value {
				change.Yen = &value
			}
		}
		rule.Exceptions[key] = change
		next, e := lookup()
		if e != nil {
			return adjustmentDraft{}, e
		}
		if next.Review {
			return ask("移動先の月にカード請求があります。請求内訳を確認してください。")
		}
		if old.Payment == next.Payment && old.Yen == next.Yen {
			return ask("現在の入出金日と金額と同じです。")
		}
		return adjustmentDraft{Rule: rule, Before: old, After: next}, nil
	}
	return adjustmentDraft{}, ErrSchedule
}
