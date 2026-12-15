package consult

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type AllocationRequest struct {
	Version, Start, Priority string
	Reserve                  *int64
	ExcludeEstimatedIncome   bool
}

var allocationQuestion = regexp.MustCompile(`^(解約後の)?(?:食費を維持して、?)?(?:(\d{4}-\d\d-\d\d)の)?日用品と交際費(の配分は|にいくら使える|はいくら使える)$`)

var reserveQuestion = regexp.MustCompile(`^(解約後の)?(?:食費を維持して、?)?(?:(\d{4}-\d\d-\d\d)の)?(日用品|交際費)[にはを](?:あと)?(` + cardYen + `)円(?:を)?確保(?:して|したら|すると|するなら)?、?(?:(日用品|交際費)(?:に|は)(?:いくら使える|いくら|あといくら使える))?$`)
var reserveRevision = regexp.MustCompile(`^(?:では|じゃあ)?(` + cardYen + `)円?(?:なら|にして|では)?$`)

const releaseReserve = "指定額を外して配分"

func (s Snapshot) followAllocation(previous *AllocationRequest, stop *stopView, raw string) (Reply, bool, error) {
	q := AllocationRequest{Version: s.Version}
	if previous != nil {
		q = *previous
	} else if stop != nil {
		q.Start = stop.room.Start
		q.ExcludeEstimatedIncome = stop.exclude
	}
	if raw == compareAllocation || raw == "この配分で予算を比較して" {
		if previous == nil {
			return Reply{Version: s.Version, LocalPreview: true, Text: "先に日用品と交際費の配分を試算してください。"}, true, nil
		}
		r, e := s.previewAllocation(q, stop)
		return r, true, e
	}
	input := narrowNumbers(raw)
	reserve := reserveQuestion.FindStringSubmatch(input)
	allocation := allocationQuestion.FindStringSubmatch(input)
	if stop == nil && (reserve != nil || allocation != nil) && strings.HasPrefix(input, "解約後の") {
		return Reply{Version: s.Version, LocalPreview: true, Text: "先に終了するサービスと解約日を指定して試算してください。"}, true, nil
	}
	if m := reserve; m != nil {
		if m[3] == m[5] {
			return Reply{Version: s.Version, LocalPreview: true, allocation: &q, stopView: stop, Text: "確保したい費目と、残りを確認したい費目を分けて指定してください。"}, true, nil
		}
		if m[2] != "" {
			q.Start = m[2]
		}
		n := cardAmount(m[4])
		q.Priority, q.Reserve = m[3], &n
	} else if m := reserveRevision.FindStringSubmatch(input); m != nil && previous != nil {
		if previous.Reserve == nil {
			return Reply{Version: s.Version, LocalPreview: true, allocation: &q, stopView: stop, Text: "日用品と交際費のどちらに確保しますか？ 費目と金額を一緒に入力してください。"}, true, nil
		}
		n := cardAmount(m[1])
		q.Reserve = &n
	} else if m := allocation; m != nil {
		if m[2] != "" {
			q.Start = m[2]
		}
	} else if previous != nil {
		switch raw {
		case releaseReserve:
			q.Reserve = nil
		case "交際費を優先して配分":
			q.Reserve = nil
			q.Priority = "交際費"
		case "日用品を優先して配分":
			q.Reserve = nil
			q.Priority = "日用品"
		case "見込み入金を除くと":
			q.ExcludeEstimatedIncome = true
		case "見込み入金を含めると":
			q.ExcludeEstimatedIncome = false
		default:
			return Reply{}, false, nil
		}
	} else {
		return Reply{}, false, nil
	}
	r, e := s.allocate(q, stop)
	return r, true, e
}

func keepPayments(events []forecast.Event, omit map[string]bool) []forecast.Event {
	if len(omit) == 0 {
		return events
	}
	return slices.DeleteFunc(events, func(e forecast.Event) bool { return omit[e.ID] })
}

func (s Snapshot) allocate(q AllocationRequest, stop *stopView) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if q.Reserve != nil && (q.Priority == "" || *q.Reserve < 0 || *q.Reserve > 999999999) {
		return Reply{}, ErrStep
	}
	if q.Priority == "" {
		q.Priority = "日用品"
	}
	second := "交際費"
	if q.Priority == "交際費" {
		second = "日用品"
	} else if q.Priority != "日用品" {
		return Reply{}, ErrStep
	}
	if q.Start != "" {
		if _, _, e := dates(q.Start, q.Start); e != nil {
			return Reply{}, ErrStep
		}
	}
	r := Reply{Version: s.Version, LocalPreview: true, allocation: &q, stopView: stop}
	indexes := [3]int{-1, -1, -1}
	for j, cat := range []string{"食費", q.Priority, second} {
		for i, b := range s.Budgets {
			if b.Category != cat || b.End < s.since() || b.Start > s.End || (q.Start != "" && b.Start != q.Start) || (q.Start == "" && b.Start > s.since()) {
				continue
			}
			if indexes[j] >= 0 {
				r.Text = cat + "の予算が複数あります。対象期間を確認してください。"
				return r, nil
			}
			indexes[j] = i
		}
		if indexes[j] < 0 {
			r.Text = cat + "の予算が見つかりません。3費目に同じ期間を設定してください。"
			return r, nil
		}
		b := s.Budgets[indexes[j]]
		food := s.Budgets[indexes[0]]
		if b.Start != food.Start || b.End != food.End || b.End > s.End || !(b.Mode == "daily" || b.Mode == "hold" || b.Mode == "dated" && b.Payment <= s.End && (b.Payment >= s.since() || s.ForecastStart != "")) {
			r.Text = cat + "の期間と支払日を確認してください。3費目の期間をそろえ、見通しの範囲で日割りか支払日を指定してください。"
			return r, nil
		}
	}
	food := s.Budgets[indexes[0]]
	q.Start = food.Start
	opts := &fundingSelection{exclude: q.ExcludeEstimatedIncome}
	if stop != nil {
		v := *stop
		v.exclude = opts.exclude
		v.room.Start = q.Start
		r.stopView = &v
		opts.stopOmit = v.result.omit
		r.Text = strings.Join(v.names, "、") + "を" + v.result.Cutoff + "まで利用する試算です。\n"
	}
	base, e := s.base()
	if e != nil {
		return Reply{}, e
	}
	base = keepPayments(base, opts.stopOmit)
	income := s.estimatedIncome(s.since(), s.End, "")
	scope := "見込み入金を含む"
	if opts.exclude {
		omitEstimatedIncome(base, income)
		scope = "見込み入金を除外"
	}
	r.Text += fmt.Sprintf("%s（%s）\n食費の残り%d円とほかの予算を維持し、%sを優先します。", sourcePeriod(food.Start, food.End), scope, max(0, food.Limit-food.Spent), q.Priority)
	// 後順位の残額をいったんゼロにし、先に確保した額を次の計算に含める。
	trial := s
	trial.Budgets = slices.Clone(s.Budgets)
	trial.Budgets[indexes[2]].Limit = trial.Budgets[indexes[2]].Spent
	for _, i := range indexes[1:] {
		b := s.Budgets[i]
		trial.Budgets[i] = b
		room, e := trial.spendingLimit(RoomRequest{s.Version, b.ID}, opts)
		if e != nil {
			return Reply{}, e
		}
		amount := room.WithinBudget
		if i == indexes[1] && q.Reserve != nil {
			amount = *q.Reserve
			if amount > math.MaxInt64-b.Spent {
				return Reply{}, ErrChange
			}
		}
		trial.Budgets[i].Limit = b.Spent + amount
		payment := b.Payment
		if b.Mode == "daily" {
			payment = "日割り"
		} else if b.Mode == "hold" {
			payment = "残額をまとめて確保"
		} else {
			payment = max(payment, s.since())
		}
		if i == indexes[1] && q.Reserve != nil {
			r.Text += fmt.Sprintf("\n%sにこれから%d円を確保する想定です（%s）。使用済み%d円、予算残%d円。", b.Category, amount, payment, b.Spent, room.Remaining)
			if amount > room.Remaining {
				r.Text += fmt.Sprintf("予算残を%d円超えます。", amount-room.Remaining)
			}
			if !room.Feasible {
				r.Text += "両方を使わなくても日末に不足が生じます。"
			} else if amount > room.Maximum {
				r.Text += fmt.Sprintf("%sを使わず追加収入もない場合、確保できる上限は%d円です。", second, room.Maximum)
			}
			continue
		}
		r.Text += fmt.Sprintf("\n%sはあと%d円（%s）。使用済み%d円、予算残%d円。", b.Category, amount, payment, b.Spent, room.Remaining)
		if cut := room.Remaining - room.WithinBudget; cut > 0 {
			r.Text += fmt.Sprintf("残りの支出を%d円抑えます。", cut)
		}
	}
	final, e := trial.scenario(base, nil, nil)
	if e != nil {
		return Reply{}, e
	}
	plan := summarizeFunding(final.Forecast, "")
	if plan.Total > 0 {
		d := plan.Deadlines[0]
		if d.Date < q.Start {
			r.Text += "\nほかの期間は元の予算で計算しています。対象期間より前に不足が発生します。"
		}
		if q.Reserve == nil {
			r.Text += "\n両方を使わなくても追加の手取りが必要です。"
		} else {
			r.Text += "\n指定額を確保すると、" + second + "を使わなくても追加の手取りが必要です。"
		}
		r.Text += fmt.Sprintf("%sまでに%d円、%sまでに累計%d円です。", d.Date, d.Additional, s.End, plan.Total)
	} else {
		r.Text += "\nこの配分なら" + s.End + "まで日末の不足はありません。"
	}
	if len(plan.DebitRisks) > 0 {
		d := plan.DebitRisks[0]
		r.Text += fmt.Sprintf("%sに出金が先だと%d円不足します。", d.Date, d.Additional)
	}
	// 使用済み分を含む予算総額を保存候補にする。超過済みの予算は、残額ゼロなら変更しない。
	for _, i := range indexes[1:] {
		b := s.Budgets[i]
		limit := trial.Budgets[i].Limit
		if limit == max(b.Limit, b.Spent) {
			continue
		}
		if limit > 999999999 {
			r.allocationChanges = nil
			r.Text += "変更後の予算総額が入力上限を超えるため、予算案にはできません。"
			break
		}
		r.allocationChanges = append(r.allocationChanges, Change{ID: b.ID, Limit: &limit})
	}
	// 比較側でも指定額を維持する。元の予算残に戻すのはもう一方だけ。
	comparison := "両方の予算残を使い切ると"
	trial.Budgets[indexes[2]] = s.Budgets[indexes[2]]
	if q.Reserve == nil {
		trial.Budgets[indexes[1]] = s.Budgets[indexes[1]]
	} else {
		comparison = "指定額を確保して" + second + "の予算残を使い切ると"
	}
	full, e := trial.scenario(base, nil, nil)
	if e != nil {
		return Reply{}, e
	}
	if f := summarizeFunding(full.Forecast, ""); f.Total > 0 && (q.Reserve == nil || f.Total > plan.Total) {
		r.Text += fmt.Sprintf("\n%s、最初の不足日は%sで、%sまでに累計%d円の追加手取りが必要です。", comparison, f.Deadlines[0].Date, s.End, f.Total)
	}
	if n, _ := s.unknownCounts(); n > 0 {
		r.Text += fmt.Sprintf("未確認の入出金%d件は計算外です。", n)
	}
	if len(final.Undated) > 0 {
		r.Text += fmt.Sprintf("支払日未定の予算%d件は計算外です。", len(final.Undated))
	}
	r.Text += "予算や予定は変更していません。"
	r.Sources = []Source{source("生活費の配分", sourcePeriod(s.since(), s.End), r.Text)}
	r.SpendingChoices = []string{second + "を優先して配分"}
	if q.Reserve != nil {
		r.SpendingChoices = []string{releaseReserve}
	}
	if len(r.allocationChanges) > 0 {
		r.SpendingChoices = append(r.SpendingChoices, compareAllocation)
	}
	if len(income) > 0 {
		choice := stopExclude
		if opts.exclude {
			choice = stopInclude
		}
		r.SpendingChoices = append(r.SpendingChoices, choice)
	}
	var prev, next string
	for _, b := range s.Budgets {
		if b.Category != "食費" || b.End < s.since() || b.Start > s.End {
			continue
		}
		if b.Start < q.Start && b.Start > prev {
			prev = b.Start
		}
		if b.Start > q.Start && (next == "" || b.Start < next) {
			next = b.Start
		}
	}
	for _, start := range []string{prev, next} {
		if start != "" {
			r.SpendingChoices = append(r.SpendingChoices, start+"の日用品と交際費の配分は？")
		}
	}
	return r, nil
}
