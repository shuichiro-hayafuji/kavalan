package consult

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 回答文から期間を推定せず、実際に取得した対象期を保持する。
type recurringContext struct {
	categories []string
	spans      []Query
	choosing   bool
	shift      int
}

func (c *recurringContext) record(q Query, result *RecurringChange) {
	c.categories = result.categories
	p := result.Current
	q.Start, q.End = p.Start, p.End
	if slices.Contains(c.spans, q) {
		return
	}
	// 次期を求めるために照会した直前の1期間は、比較に含まれていれば重ねない。
	if prev := result.Previous; prev != nil {
		c.spans = slices.DeleteFunc(c.spans, func(other Query) bool {
			return other.Kind == "recurring_period" && other.Category == q.Category && other.Start == prev.Start && other.End == prev.End
		})
	}
	c.spans = append(c.spans, q)
}

func recurringLabel(category string) string {
	if category == "" {
		return "全費目"
	}
	return category
}
func (r *Reply) recurringChoices(s Snapshot) {
	c := r.recurring
	if len(c.spans) != 1 || c.choosing {
		return
	}
	q := c.spans[0]
	if q.Category != "" {
		r.SpendingChoices = append(r.SpendingChoices, "次の増額はいつ？", stopQuestion, "この期間でやめたら？")
		r.SpendingChoices = append(r.SpendingChoices, "全費目で比較")
	} else {
		for _, name := range c.categories {
			if name == "全費目" || len(name) > 72 || strings.TrimSpace(name) != name || strings.ContainsAny(name, "\r\n") {
				continue
			}
			label := name + "だけなら？"
			if !slices.Contains(r.SpendingChoices, label) {
				r.SpendingChoices = append(r.SpendingChoices, label)
			}
			if len(r.SpendingChoices) == 3 {
				break
			}
		}
	}
	if q.End < s.End {
		r.SpendingChoices = append(r.SpendingChoices, "その次の月は？")
	}
	if q.Start > s.Start {
		r.SpendingChoices = append(r.SpendingChoices, "その前の月は？")
	}
}

func (c recurringContext) choose(r Reply) Reply {
	c.choosing = true
	r.recurring = c
	r.Text = "どの継続支出の照会を基準にしますか？"
	for i, q := range c.spans {
		mode := "対象期のみ"
		if q.Kind == "recurring_change" {
			mode = "前期比"
		}
		r.Text += fmt.Sprintf("\n%d番　%s ・ %s ・ %s", i+1, sourcePeriod(q.Start, q.End), recurringLabel(q.Category), mode)
		r.SpendingChoices = append(r.SpendingChoices, fmt.Sprintf("%d番の期間で", i+1))
	}
	return r
}

func (c recurringContext) follow(s Snapshot, question string) (Reply, bool, error) {
	if len(c.spans) == 0 || len(question) > 512 {
		return Reply{}, false, nil
	}
	raw := strings.TrimRight(strings.TrimSpace(question), "？?。")
	r := Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}
	var category string
	filter := false
	switch raw {
	case "このサービスを今月末で解約したら", "今月末で解約したら", "このサービスを今月でやめたら", "今月でやめたら", "今月末でやめたら", "今月で解約したら":
		return c.stop(s, r, false)
	case "この期間でやめたら", "この期間で解約したら":
		return c.stop(s, r, true)
	case "その次の月は", "その次の月", "その翌月は", "その次は", "次の期間は", "次期は":
		c.shift = 1
	case "その前の月は", "その前の月", "その前は", "前の期間は", "前期は":
		c.shift = -1
	case "全費目で比較", "全費目に戻して":
		filter = true
	default:
		if m := spendingChoice.FindStringSubmatch(raw); c.choosing && m != nil {
			n, _ := strconv.Atoi(m[1])
			if n > len(c.spans) {
				return c.choose(r), true, nil
			}
			c.spans = c.spans[n-1 : n]
			c.choosing = false
		} else {
			m := spendingFilter.FindStringSubmatch(raw)
			if m == nil {
				return Reply{}, false, nil
			}
			name := strings.TrimSpace(m[1])
			if name != "全費目" {
				for _, rule := range s.Schedule.Rules {
					if rule.Yen < 0 && rule.Category == name {
						category = name
						break
					}
				}
				if category == "" {
					if strings.ContainsAny(name, "円¥￥") {
						return Reply{}, false, nil
					}
					if !strings.Contains(raw, "だけ") && !strings.Contains(raw, "絞って") {
						return Reply{}, false, nil
					}
					r.Text = "その名前の継続支出が見つかりません。登録した費目名で「動画だけなら？」のように指定してください。"
					if c.choosing {
						return c.choose(r), true, nil
					}
					r.recurring = c
					return r, true, nil
				}
			}
			filter = true
		}
	}
	if filter {
		var distinct []Query
		for _, q := range c.spans {
			q.Category = category
			if !slices.Contains(distinct, q) {
				distinct = append(distinct, q)
			}
		}
		c.spans = distinct
	}
	if len(c.spans) > 1 {
		return c.choose(r), true, nil
	}
	q := c.spans[0]
	day := q.Start
	if c.shift != 0 {
		if c.shift > 0 && q.End >= s.End || c.shift < 0 && q.Start <= s.Start {
			r.Text = "その期間は記録範囲外です。直前の対象期は" + sourcePeriod(q.Start, q.End) + "です。"
			r.recurring = recurringContext{spans: c.spans, categories: c.categories}
			return r, true, nil
		}
		if c.shift > 0 {
			day = q.End
		}
		d, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return Reply{}, true, err
		}
		day = d.AddDate(0, 0, c.shift).Format(time.DateOnly)
	}
	q.Start, q.End = day, day
	selected, err := s.Select(q)
	if err != nil {
		return Reply{}, true, err
	}
	r.recurring.record(q, selected.Recurring)
	r.Sources = append(r.Sources, selectionSource(q, selected))
	r.Text = recurringLabel(q.Category) + "の継続支出を確認しました。" + selected.Recurring.Description()
	return r, true, nil
}
