package consult

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// 直前の照会で実際に集計した範囲を使う。回答文や品名から日付を推定しない。
type spendingContext struct {
	ranges   []Query
	category string
	choosing bool
}

var spendingFilter = regexp.MustCompile(`^(?:では|じゃあ|それなら)?[、 ]*(.+?)(?:だけなら|だけだと|だけで|だけ|だけにして|のみなら|に絞って|なら|はどう)$`)
var spendingChoice = regexp.MustCompile(`^([1-6])番の期間で$`)

func (c spendingContext) follow(s Snapshot, question string) (Reply, bool, error) {
	if len(c.ranges) == 0 || len(question) > 512 {
		return Reply{}, false, nil
	}
	raw := strings.TrimRight(strings.TrimSpace(question), "？?。")
	r := Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}
	if m := spendingChoice.FindStringSubmatch(raw); c.choosing && m != nil {
		n, _ := strconv.Atoi(m[1])
		if n > len(c.ranges) {
			return Reply{}, true, ErrStep
		}
		c.ranges = c.ranges[n-1 : n]
		c.choosing = false
	} else {
		category := ""
		if raw != "全費目で比較" && raw != "全費目に戻して" {
			m := spendingFilter.FindStringSubmatch(raw)
			if m == nil {
				return Reply{}, false, nil
			}
			category = strings.TrimSpace(m[1])
			if category == "全費目" {
				category = ""
			} else if category == "" || !slices.ContainsFunc(s.Budgets, func(b Budget) bool { return b.Category == category }) {
				return Reply{}, false, nil
			}
		}
		c.category = category
	}
	label := c.category
	if label == "" {
		label = "全費目"
	}
	for i, q := range c.ranges {
		for _, other := range c.ranges[:i] {
			if q.Start <= other.End && other.Start <= q.End {
				c.choosing = true
				r.spending = c
				r.Text = label + "を集計する期間が重なっています。どの期間を使いますか？"
				for j, span := range c.ranges {
					r.Text += fmt.Sprintf("\n%d番　%s", j+1, sourcePeriod(span.Start, span.End))
					r.SpendingChoices = append(r.SpendingChoices, fmt.Sprintf("%d番の期間で", j+1))
				}
				return r, true, nil
			}
		}
	}
	r.Text = "直前と同じ期間で" + label + "の登録済みの購入と引落を集計しました。"
	if len(c.ranges) == 1 {
		r.Text = sourcePeriod(c.ranges[0].Start, c.ranges[0].End) + "の" + label + "を集計しました。"
	}
	for _, q := range c.ranges {
		q.Category = c.category
		selected, e := s.Select(q)
		if e != nil {
			return Reply{}, true, e
		}
		r.Spending = append(r.Spending, selected.Spending...)
		r.Sources = append(r.Sources, selectionSource(q, selected))
	}
	if !slices.ContainsFunc(r.Spending, func(row SpendingSummary) bool { return row.Count+row.DueCount > 0 }) {
		r.Text += "該当する購入・引落の記録はありません。"
	}
	r.spending = c
	return r, true, nil
}

func (r *Reply) spendingChoices(s Snapshot) {
	if len(r.spending.ranges) == 0 || r.spending.choosing {
		return
	}
	for _, name := range []string{"食費", "日用品", "交際費"} {
		if slices.ContainsFunc(s.Budgets, func(b Budget) bool { return b.Category == name }) && !slices.ContainsFunc(r.Spending, func(row SpendingSummary) bool { return row.Category == name }) {
			r.SpendingChoices = append(r.SpendingChoices, name+"だけなら？")
		}
	}
	if slices.ContainsFunc(r.Spending, func(row SpendingSummary) bool { return row.Category != "" }) {
		r.SpendingChoices = append(r.SpendingChoices, "全費目で比較")
	}
}
