package consult

import (
	"math"
	"time"
)

// RoomRequest は一つの費目の未使用分だけを変える読み取り専用の試算。
type RoomRequest struct{ Version, BudgetID string }

type SpendingRoom struct {
	Category, Start, End, Through, Mode, Payment   string
	Limit, Spent, Remaining                        int64
	Feasible                                       bool
	Maximum, WithinBudget                          int64
	Boundary                                       string
	CurrentTotal                                   int64
	CurrentDeadline                                string
	MinimumTotal                                   int64
	Deadlines                                      []Deadline
	DebitRisk                                      *Deadline
	UndatedBudgets, UnknownFacts, EstimatedIncomes int
}

// SpendingLimit は当日から予測末日までの全日で日末残高が負にならない上限を求める。
func (s Snapshot) SpendingLimit(q RoomRequest) (SpendingRoom, error) {
	if q.Version != s.Version {
		return SpendingRoom{}, ErrStale
	}
	var target Budget
	for _, b := range s.Budgets {
		if b.ID == q.BudgetID {
			target = b
			break
		}
	}
	if target.ID == "" || target.End < s.since() || target.Start > s.End {
		return SpendingRoom{}, ErrChange
	}
	first, last := max(s.since(), target.Start), target.End
	switch target.Mode {
	case "daily":
	case "dated":
		first = target.Payment
		if s.ForecastStart != "" {
			first = max(first, s.since())
		}
		last = first
	default:
		return SpendingRoom{}, ErrChange
	}
	if first < s.since() || last > s.End {
		return SpendingRoom{}, ErrChange
	}
	from, to, e := dates(first, last)
	if e != nil {
		return SpendingRoom{}, ErrChange
	}
	base, e := s.base()
	if e != nil {
		return SpendingRoom{}, e
	}
	normal, e := s.scenario(base, nil, nil)
	if e != nil {
		return SpendingRoom{}, e
	}
	trial := func(amount int64) (Scenario, error) {
		if amount > math.MaxInt64-target.Spent {
			return Scenario{}, ErrChange
		}
		limit := target.Spent + amount
		return s.scenario(base, []Change{{target.ID, &limit}}, nil)
	}
	zero, e := trial(0)
	if e != nil {
		return SpendingRoom{}, e
	}
	current := summarizeFunding(normal.Forecast, "")
	minimum := summarizeFunding(zero.Forecast, "")
	r := SpendingRoom{
		Category: target.Category, Start: target.Start, End: target.End, Through: s.End, Mode: target.Mode,
		Limit: target.Limit, Spent: target.Spent, Remaining: max(0, target.Limit-target.Spent),
		CurrentTotal: current.Total, MinimumTotal: minimum.Total, Deadlines: minimum.Deadlines,
		UndatedBudgets: len(zero.Undated), EstimatedIncomes: len(s.estimatedIncome(s.since(), s.End, "")),
	}
	if target.Mode == "dated" {
		r.Payment = first
	}
	for _, f := range s.Facts {
		if f.Confidence == "unknown" && (f.Date == "" || f.Date >= s.since() && f.Date <= s.End) && s.linked[f.ID] == "" {
			r.UnknownFacts++
		}
	}
	if len(current.Deadlines) > 0 {
		r.CurrentDeadline = current.Deadlines[0].Date
	}
	if minimum.Total > 0 {
		return r, nil
	}
	// N日の日割りでは、k日目までの支出は floor(金額/N)*k と先頭k日分の余り。
	// 使える残高をkで割り戻し、どの日の制約も超えない最小値を採る。一括払いはN=1。
	n := int64(to.Sub(from)/(24*time.Hour)) + 1
	var k int64
	r.Maximum = math.MaxInt64
	for _, d := range zero.Forecast.Days {
		if d.Date < first {
			continue
		}
		if k < n {
			k++
		}
		quotient, rem := d.Closing/k, d.Closing%k
		if quotient > (math.MaxInt64-rem)/n {
			continue
		}
		if capacity := quotient*n + rem; capacity < r.Maximum || capacity == r.Maximum && r.Boundary == "" {
			r.Maximum, r.Boundary = capacity, d.Date
		}
	}
	best, e := trial(r.Maximum)
	if e != nil {
		return SpendingRoom{}, e
	}
	r.Feasible = true
	r.WithinBudget = min(r.Remaining, r.Maximum)
	for _, d := range best.Forecast.Days {
		if d.Closing < 0 {
			return SpendingRoom{}, ErrChange
		}
		if d.DebitFirstGap > 0 && r.DebitRisk == nil {
			r.DebitRisk = &Deadline{Date: d.Date, Additional: d.DebitFirstGap}
		}
	}
	return r, nil
}

// previewRoom は同じ家計版で直前に一つだけ照会した予算を再計算する。
func (s Snapshot) previewRoom(id string) (Reply, error) {
	r := Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}
	if id == "" {
		r.Text = "先に費目と期間を指定して、追加収入なしで使える上限を一つ確認してください。"
		return r, nil
	}
	room, err := s.SpendingLimit(RoomRequest{s.Version, id})
	if err != nil {
		return Reply{}, err
	}
	if !room.Feasible {
		return Reply{}, ErrChange
	}
	limit := room.Spent + room.Maximum
	r.Sources = append(r.Sources, source("日末残高で見た上限を再計算", room.Category+" ・ "+sourcePeriod(room.Start, room.End), "利用済み額に、他の予算を維持して使える上限を加算。見込み入金を含めて"+room.Through+"まで確認。"))
	if limit == room.Limit {
		r.Text = "現在の予算がすでに上限と一致しています。"
		return r, nil
	}
	p := Preview{Version: s.Version, Changes: []Change{{ID: id, Limit: &limit}}}
	c, err := s.Compare(p.Changes)
	if err != nil {
		return Reply{}, err
	}
	r.Proposals = []Proposal{{p, c}}
	r.Text = room.Category + "の利用済み額に、日末残高で見た上限を加えた予算案です。まだ反映していません。"
	if limit > room.Limit {
		r.Text += "現在の予算より増額する案です。"
	}
	if room.DebitRisk != nil {
		r.Text += "出金が先なら" + room.DebitRisk.Date + "に一時的な不足が生じます。"
	}
	return r, nil
}
