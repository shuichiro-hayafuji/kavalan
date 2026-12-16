package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

const dailyAmount = `([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)`

var dailyBudgetQuestion = regexp.MustCompile(`^(?:` + dateToken + `からの?)?(食費|交際費|日用品)(?:の予算)?(?:を|は)(?:1日(?:あたり)?|毎日|日額) *` + dailyAmount + `円(?:にしたい|にして|にしたら|で試算して|にすると|なら|に)?(?:、?副業(?:は|で)いくら必要)?[？?。]?$`)
var dailyFollow = regexp.MustCompile(`^(?:1日(?:あたり)?|毎日|日額)? *` + dailyAmount + `円?(?:なら|にしたら|にして|で試算して)?[？?。]?$`)
var dailyMarker = regexp.MustCompile(`(?:^|[^0-9])1日(?:あたり)?|毎日|日額`)

var offsetQuestion = regexp.MustCompile(`^(?:` + dateToken + `からの?)?(食費)(?:を|は)(?:1日(?:あたり)?|毎日|日額) *` + dailyAmount + `円(?:にして|で|のまま)、?交際費(?:で|を)調整(?:して|したら|すると)?(?:、?副業はいくら必要)?[？?。]?$`)

var periodMarker = regexp.MustCompile(`^(?:` + dateToken + `からの?)?(?:食費|交際費|日用品)(?:の予算)?(?:を|は|の)(?:残り予算|残り|残額|期間総額|予算総額|総額)(?:を|は|で)? *[-+0-9,]`)
var periodQuestion = regexp.MustCompile(`^(?:` + dateToken + `からの?)?(食費|交際費|日用品)(?:の予算)?(?:を|は|の)(残り予算|残り|残額|期間総額|予算総額|総額)(?:を|は|で)? *` + dailyAmount + `円(?:にして|にしたい|にしたら|なら|で試算して|で)?(?:、?(?:足りなければ|不足分は)?(交際費)(?:で|を)調整(?:して|したら)?)?(?:、?副業(?:は|で)いくら必要)?[？?。]?$`)

type dailyTarget struct {
	unit                        string
	category, start, amount, id string
	offset                      bool
	offsetID                    string
}

func dailyInput(t consult.Turn) (dailyTarget, bool) {
	q := strings.TrimSpace(t.Question)
	if p := periodQuestion.FindStringSubmatch(q); p != nil {
		start := t.Start
		if p[1] != "" {
			start = consultationDate(t, p[1])
		}
		unit := "total"
		if strings.HasPrefix(p[3], "残") {
			unit = "remaining"
		}
		return dailyTarget{category: p[2], start: start, amount: p[4], unit: unit, offset: p[5] != ""}, true
	}
	m := offsetQuestion.FindStringSubmatch(q)
	offset := m != nil
	if !offset {
		m = dailyBudgetQuestion.FindStringSubmatch(q)
	}
	if m != nil {
		start := t.Start
		if m[1] != "" {
			start = consultationDate(t, m[1])
		}
		return dailyTarget{category: m[2], start: start, amount: m[3], offset: offset}, true
	}
	if m := dailyFollow.FindStringSubmatch(q); m != nil && len(t.Previous) > 0 {
		var prior struct{ Daily *consult.DailyConversion }
		if json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &prior) == nil && prior.Daily != nil {
			d := prior.Daily
			target := dailyTarget{category: d.Category, start: d.Start, amount: m[1], id: d.BudgetID}
			if d.Offset != nil {
				target.offset = true
				target.offsetID = d.Offset.BudgetID
			}
			return target, true
		}
	}
	return dailyTarget{}, false
}

func dailyBudgetStep(t consult.Turn, target dailyTarget) (string, error) {
	answer := func(msg string) (string, error) { return operation("Answer", msg) }
	n, e := strconv.ParseInt(strings.ReplaceAll(target.amount, ",", ""), 10, 64)
	if e != nil || n > 9999999 || target.start == "" {
		if target.unit != "" {
			return answer("対象期間と金額を確認してください。")
		}
		return answer("対象期間と1日分の金額を確認してください。")
	}
	step := 1
	if target.offset {
		step++
	}
	if len(t.History) == 0 {
		return operation("Query", consult.Query{Kind: "policies", Category: target.category, Start: target.start, End: target.start})
	}
	if target.offset && len(t.History) == 1 {
		return operation("Query", consult.Query{Kind: "policies", Category: "交際費", Start: target.start, End: target.start})
	}
	if len(t.History) == step {
		var selected consult.Selection
		if err := json.Unmarshal([]byte(t.History[0].Result), &selected); err != nil {
			return "", err
		}
		if len(selected.Budgets) != 1 {
			return answer("対象の日割り予算を一つ指定してください。")
		}
		b := selected.Budgets[0]
		if b.Mode != "daily" || b.End > t.End || target.id != "" && b.ID != target.id {
			return answer("対象期間内に収まる日割りの予算を指定してください。")
		}
		if start := max(t.Start, b.Start); start != target.start {
			return answer(start + "からの日額を指定してください。期間途中で日額を変える試算には対応していません。")
		}
		req := consult.DailyPreview{Version: t.Version, BudgetID: b.ID, Yen: &n}
		if target.offset {
			var other consult.Selection
			if err := json.Unmarshal([]byte(t.History[1].Result), &other); err != nil {
				return "", err
			}
			if len(other.Budgets) != 1 {
				return answer("調整する交際費の期間を一つ指定してください。")
			}
			o := other.Budgets[0]
			if o.Mode != "dated" || o.Start != b.Start || o.End != b.End || o.Payment > t.End || target.offsetID != "" && o.ID != target.offsetID {
				return answer("食費と同じ期間で、予測期間内に支払う一括の交際費を指定してください。")
			}
			req.OffsetBudgetID = o.ID
		}
		if target.unit != "" {
			return operation("PeriodPreview", consult.PeriodPreview{Version: t.Version, BudgetID: b.ID, OffsetBudgetID: req.OffsetBudgetID, Yen: &n, Unit: target.unit})
		}
		return operation("DailyPreview", req)
	}
	var c consult.Comparison
	if err := json.Unmarshal([]byte(t.History[step].Result), &c); err != nil {
		return "", err
	}
	d := c.Daily
	if d == nil {
		return answer("日割りの条件を確認してください。")
	}
	msg := fmt.Sprintf("%sの利用済み%d円に、1日%d円の%d日分を加えると、期間予算は%d円です。", d.Category, d.Spent, d.Yen, d.Days, d.Limit)
	if o := d.Offset; o != nil {
		if o.Reduction > 0 {
			msg += fmt.Sprintf("食費だけを変えると必要な追加手取りは%d円です。交際費を%d円減らす案です。", o.DailyOnly.Total, o.Reduction)
		} else {
			msg += "交際費を減らしても必要な手取りは変わりません。"
		}
	}
	if len(c.Differences) == 0 {
		msg += "現行の予算と同額です。"
	}
	if a := c.Impact.Proposed; a.Total > 0 {
		msg += fmt.Sprintf("最初の補填期限は%sです。%sまでの全期間で手取り%d円が必要です。", a.FirstDeadline, c.Impact.Through, a.Total)
	} else {
		msg += "日末の不足を補う追加収入は不要です。"
	}
	return answer(msg)
}
