package consult

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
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

func (q AllocationRequest) validate(version string) error {
	if q.Version != version {
		return ErrStale
	}
	if q.Reserve != nil && (q.Priority == "" || *q.Reserve < 0 || *q.Reserve > 999999999) {
		return ErrStep
	}
	if q.Priority != "" && q.Priority != "日用品" && q.Priority != "交際費" {
		return ErrStep
	}
	if q.Start != "" {
		if _, _, e := dates(q.Start, q.Start); e != nil {
			return ErrStep
		}
	}
	return nil
}

func (s Snapshot) allocate(q AllocationRequest, stop *stopView) (Reply, error) {
	if err := q.validate(s.Version); err != nil {
		return Reply{}, err
	}
	if q.Priority == "" {
		q.Priority = "日用品"
	}
	r := Reply{Version: s.Version, LocalPreview: true, allocation: &q, stopView: stop}
	budgets := s.projectionBudgets()
	indexes, issue := s.projectionWindow().LivingCosts(budgets, q.Start, q.Priority)
	if issue != nil {
		switch issue.Reason {
		case domain.ErrAmbiguousBudget:
			r.Text = issue.Category + "の予算が複数あります。対象期間を確認してください。"
		case domain.ErrMissingBudget:
			r.Text = issue.Category + "の予算が見つかりません。3費目に同じ期間を設定してください。"
		default:
			r.Text = issue.Category + "の期間と支払日を確認してください。3費目の期間をそろえ、見通しの範囲で日割りか支払日を指定してください。"
		}
		return r, nil
	}
	food := budgets[indexes[0]]
	second := budgets[indexes[2]].Category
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
	allocation, e := application.AllocateSpending(s.projectionWindow(), base, budgets, budgets[indexes[1]].ID, budgets[indexes[2]].ID, q.Reserve)
	if e != nil {
		return Reply{}, e
	}
	for j, room := range allocation.Shares {
		b, amount := room.Budget, room.Amount
		payment := b.Payment
		if b.Mode == "daily" {
			payment = "日割り"
		} else if b.Mode == "hold" {
			payment = "残額をまとめて確保"
		} else {
			payment = max(payment, s.since())
		}
		if j == 0 && q.Reserve != nil {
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
		if cut := room.Remaining - room.Amount; cut > 0 {
			r.Text += fmt.Sprintf("残りの支出を%d円抑えます。", cut)
		}
	}
	plan := allocation.Funding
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
	for _, c := range allocation.Changes {
		r.allocationChanges = append(r.allocationChanges, Change(c))
	}
	if allocation.OverLimit {
		r.Text += "変更後の予算総額が入力上限を超えるため、予算案にはできません。"
	}
	comparison := "両方の予算残を使い切ると"
	if q.Reserve != nil {
		comparison = "指定額を確保して" + second + "の予算残を使い切ると"
	}
	if f := allocation.Full; f.Total > 0 && (q.Reserve == nil || f.Total > plan.Total) {
		r.Text += fmt.Sprintf("\n%s、最初の不足日は%sで、%sまでに累計%d円の追加手取りが必要です。", comparison, f.Deadlines[0].Date, s.End, f.Total)
	}
	if n, _ := s.unknownCounts(); n > 0 {
		r.Text += fmt.Sprintf("未確認の入出金%d件は計算外です。", n)
	}
	if allocation.Undated > 0 {
		r.Text += fmt.Sprintf("未配分の予算%d件は計算外です。", allocation.Undated)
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
