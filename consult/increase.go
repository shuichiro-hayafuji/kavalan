package consult

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

type IncreaseReport struct {
	Items []Increase
	More  int
}
type Increase struct {
	category                   string
	Use                        string
	Earlier                    bool
	Regular, Total, Extra      int64
	Payments                   []IncreasePayment
	Outside, Included, Undated int64
}
type IncreasePayment struct {
	Date               string
	Amount             int64
	Estimated, Pending bool
}

func (i Increase) first() string {
	if !i.Earlier {
		return i.Use
	}
	return i.Payments[0].Date
}

func (s Snapshot) increaseQuery(q Query) (Selection, error) {
	if q.Start < s.since() || q.Category != "" && strings.TrimSpace(q.Category) == "" {
		return Selection{}, ErrCandidate
	}
	schedule, e := s.scheduleFor(s.Schedule)
	if e != nil {
		return Selection{}, e
	}
	base := map[string]int64{}
	for _, rule := range s.Schedule.Rules {
		base[rule.ID] = rule.Yen
	}
	payments := s.recurringPayments()
	report := &IncreaseReport{Items: []Increase{}}
	for _, l := range schedule.Lines {
		if l.Use > q.End || q.Category != "" && l.Category != q.Category {
			continue
		}
		regular := base[l.Key[:len(l.Key)-8]]
		if regular >= 0 || regular == math.MinInt64 || l.Yen >= regular {
			continue
		}
		x := Increase{category: l.Category, Regular: -regular, Total: -l.Yen, Extra: regular - l.Yen, Earlier: l.Use < q.Start}
		if !x.Earlier {
			x.Use = l.Use
		}
		for _, v := range payments(l) {
			if v.included {
				x.Included += v.amount
				continue
			}
			if v.date == "" {
				x.Undated += v.amount
				continue
			}
			if v.date < q.Start || v.date > q.End {
				x.Outside += v.amount
				continue
			}
			x.Payments = append(x.Payments, IncreasePayment{v.date, v.amount, v.estimated, v.pending})
		}
		if len(x.Payments) == 0 && (x.Earlier || x.Included == x.Total) {
			continue
		}
		slices.SortStableFunc(x.Payments, func(a, b IncreasePayment) int { return strings.Compare(a.Date, b.Date) })
		report.Items = append(report.Items, x)
	}
	slices.SortStableFunc(report.Items, func(a, b Increase) int { return strings.Compare(a.first(), b.first()) })
	if n := len(report.Items); n > 8 {
		report.More = n - 8
		report.Items = report.Items[:8]
	}
	return Selection{Version: s.Version, Start: q.Start, End: q.End, Increases: report}, nil
}

func (r IncreaseReport) description() string {
	if len(r.Items) == 0 {
		return "対象期間の登録済みの継続支出に、通常額を上回る回は見つかりませんでした。"
	}
	var lines []string
	for _, x := range r.Items {
		use := x.Use + " 利用"
		if x.Earlier {
			use = "対象期間より前の利用"
		}
		use = x.category + "　" + use
		msg := fmt.Sprintf("%s。通常%d円 → 総額%d円（+%d円）。", use, x.Regular, x.Total, x.Extra)
		for _, p := range x.Payments {
			status := "確定"
			if p.Pending {
				status = "未確認・残高計算外"
			} else if p.Estimated {
				status = "見込み"
			}
			msg += fmt.Sprintf(" %sに%d円引落（%s）。", p.Date, p.Amount, status)
		}
		if x.Outside > 0 {
			msg += fmt.Sprintf(" 対象期間外の支払いは%d円です。", x.Outside)
		}
		if x.Included > 0 {
			msg += fmt.Sprintf(" 基準残高に反映済みの%d円は再計上しません。", x.Included)
		}
		if x.Undated > 0 {
			msg += fmt.Sprintf(" 支払日未確認の%d円は残高計算外です。", x.Undated)
		}
		lines = append(lines, msg)
	}
	if r.More > 0 {
		lines = append(lines, fmt.Sprintf("ほか%d件。費目を指定すると絞り込めます。", r.More))
	}
	return strings.Join(lines, "\n")
}

var increaseIntent = regexp.MustCompile(`^(?:(.+?)の)?次の増額(?:はいつ|はいつでいくら|は|月は|を教えて)?$`)

func (s Snapshot) increaseQuestion(raw string, c recurringContext) (Reply, bool, error) {
	q := Query{Kind: "recurring_increase", Start: s.since(), End: s.End}
	switch raw {
	case "次に増額する支出は", "増額する支出を教えて", "増額月と支払日を確認":
	default:
		m := increaseIntent.FindStringSubmatch(raw)
		if m == nil {
			return Reply{}, false, nil
		}
		q.Category = m[1]
		if q.Category == "" && len(c.spans) == 1 {
			q.Category = c.spans[0].Category
		}
	}
	result, e := s.Select(q)
	if e != nil {
		return Reply{}, true, e
	}
	r := Reply{Version: s.Version, LocalPreview: true, increaseLocal: true, Text: result.Increases.description(), Sources: []Source{selectionSource(q, result)}}
	if q.Category == "" {
		for _, x := range result.Increases.Items {
			label := x.category + "の次の増額はいつ？"
			if len(x.category) > 72 || strings.ContainsAny(x.category, "\r\n") || slices.Contains(r.DraftChoices, label) {
				continue
			}
			r.DraftChoices = append(r.DraftChoices, label)
			if len(r.DraftChoices) == 3 {
				break
			}
		}
	} else {
		r.DraftChoices = []string{"次に増額する支出は？"}
	}
	r.offerIncreaseFunding(result.Increases)
	return r, true, nil
}
