package consult

import (
	"fmt"
	"math"
	"time"
)

// RoomRequest は一つの費目の未使用分だけを変える読み取り専用の試算。
type RoomRequest struct{ Version, BudgetID string }

// DailyRate は同じ日額が続く区間。Start と End は両方を含む。
type DailyRate struct {
	Start, End string
	Days       int
	Yen        int64
}

func dailyRates(from, to time.Time, total int64) []DailyRate {
	var rates []DailyRate
	distributeDaily(from, to, total, func(date string, amount int64) {
		if len(rates) == 0 || rates[len(rates)-1].Yen != amount {
			rates = append(rates, DailyRate{Start: date, Yen: amount})
		}
		last := &rates[len(rates)-1]
		last.Days++
		last.End = date
	})
	return rates
}

// RoomUnknown は未確認の内訳。日付未定は他の区分と重なる。
type RoomUnknown struct {
	Income, Debit, MissingAmount, Zero, Undated int
}

func (s Snapshot) roomUnknown(f Fact) bool {
	return f.Confidence == "unknown" && !s.Evidence[f.ID].Included && s.linked[f.ID] == "" &&
		(f.Date == "" || f.Date >= s.since() && f.Date <= s.End)
}

func (s Snapshot) unknownCounts() (count int, unknown RoomUnknown) {
	return s.unknownCountsThrough(s.End)
}

func (s Snapshot) unknownCountsThrough(end string) (count int, unknown RoomUnknown) {
	for _, f := range s.Facts {
		if f.Date > end || !s.roomUnknown(f) {
			continue
		}
		count++
		if f.Date == "" {
			unknown.Undated++
		}
		switch {
		case f.Yen == nil:
			unknown.MissingAmount++
		case *f.Yen > 0:
			unknown.Income++
		case *f.Yen < 0:
			unknown.Debit++
		default:
			unknown.Zero++
		}
	}
	return count, unknown
}

type RoomSimulation struct {
	TrialNet, HeldTrial    *int64
	AvailableFrom          string
	BeforeAvailable        int64
	ExcludeEstimatedIncome bool
	Moves                  []Deferral
	MoveCategories         map[string]string
}
type SpendingRoom struct {
	Simulation                                   *RoomSimulation `json:",omitempty"`
	Reserved                                     int64
	Delays                                       []DelayedIncome `json:",omitempty"`
	Unknown                                      RoomUnknown
	Draft                                        bool        `json:",omitempty"`
	BudgetDaily                                  []DailyRate `json:",omitempty"`
	Category, Start, End, Through, Mode, Payment string
	Limit, Spent, Remaining                      int64
	RoomLimit
	WithoutIncome                                  *RoomLimit `json:",omitempty"`
	UndatedBudgets, UnknownFacts, EstimatedIncomes int
}

type RoomLimit struct {
	WithinDaily           []DailyRate `json:",omitempty"`
	Feasible              bool
	Maximum, WithinBudget int64
	Boundary              string
	CurrentTotal          int64
	CurrentDeadline       string
	MinimumTotal          int64
	Deadlines             []Deadline
	DebitRisk             *Deadline
}

// SpendingLimit は当日から予測末日までの全日で日末残高が負にならない上限を求める。
func (s Snapshot) SpendingLimit(q RoomRequest) (SpendingRoom, error) {
	return s.spendingLimit(q, nil)
}
func (s Snapshot) spendingLimit(q RoomRequest, opts *fundingSelection) (SpendingRoom, error) {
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
	case "hold":
		last = first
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
	estimates := s.estimatedIncome(s.since(), s.End, "")
	r := SpendingRoom{Category: target.Category, Start: target.Start, End: target.End, Through: s.End, Mode: target.Mode,
		Limit: target.Limit, Spent: target.Spent, Remaining: max(0, target.Limit-target.Spent), EstimatedIncomes: len(estimates)}
	available := ""
	if opts != nil {
		base = keepPayments(base, opts.stopOmit)
		available = opts.available
		req := FundingRequest{Delays: opts.delays, TrialNet: opts.trial, AvailableFrom: available, ExcludeEstimatedIncome: opts.exclude, Moves: opts.moves}
		var f FundingResult
		r.Delays, f.ExcludedCount, e = s.applyIncomeTiming(base, req)
		if e != nil {
			return SpendingRoom{}, e
		}
		r.EstimatedIncomes -= f.ExcludedCount
		for _, d := range r.Delays {
			if d.Exclude {
				r.EstimatedIncomes--
			}
		}
		base, e = s.applyTrial(base, req, opts.distinct, &f)
		if e != nil {
			return SpendingRoom{}, e
		}
		var changes []Change
		base, changes, e = s.applyMoves(base, opts.moves, &f)
		if e != nil {
			return SpendingRoom{}, e
		}
		if len(changes) > 0 {
			s.Budgets = append([]Budget(nil), s.Budgets...)
			for i, b := range s.Budgets {
				for _, c := range changes {
					if b.ID == c.ID {
						s.Budgets[i].Limit = *c.Limit
						if b.ID == target.ID {
							r.Reserved = b.Limit - *c.Limit
							r.Remaining -= r.Reserved
						}
					}
				}
			}
		}
		if len(changes) > 0 || opts.trial != nil || opts.exclude {
			r.Simulation = &RoomSimulation{TrialNet: f.TrialNet, HeldTrial: f.HeldTrial, AvailableFrom: available, ExcludeEstimatedIncome: opts.exclude, Moves: opts.moves, MoveCategories: f.MoveCategories}
		}
	}
	if target.Mode == "dated" {
		r.Payment = first
	} else if target.Mode == "daily" {
		r.BudgetDaily = dailyRates(from, to, r.Remaining)
	}
	r.UnknownFacts, r.Unknown = s.unknownCounts()
	calc := func() (RoomLimit, error) {
		normal, e := s.scenario(base, nil, nil)
		if e != nil {
			return RoomLimit{}, e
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
			return RoomLimit{}, e
		}
		current := summarizeFunding(normal.Forecast, "")
		minimum := summarizeFunding(zero.Forecast, available)
		if r.Simulation != nil {
			r.Simulation.BeforeAvailable = minimum.BeforeAvailable
		}
		r.UndatedBudgets = len(zero.Undated)
		result := RoomLimit{CurrentTotal: current.Total, MinimumTotal: minimum.Total, Deadlines: minimum.Deadlines}
		if len(current.Deadlines) > 0 {
			result.CurrentDeadline = current.Deadlines[0].Date
		}
		if minimum.Total > 0 {
			return result, nil
		}
		// N日の日割りでは、k日目までの支出は floor(金額/N)*k と先頭k日分の余り。
		// 使える残高をkで割り戻し、どの日の制約も超えない最小値を採る。一括払いはN=1。
		n := int64(to.Sub(from)/(24*time.Hour)) + 1
		var k int64
		result.Maximum = math.MaxInt64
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
			if capacity := quotient*n + rem; capacity < result.Maximum || capacity == result.Maximum && result.Boundary == "" {
				result.Maximum, result.Boundary = capacity, d.Date
			}
		}
		best, e := trial(result.Maximum)
		if e != nil {
			return RoomLimit{}, e
		}
		result.Feasible = true
		result.WithinBudget = min(r.Remaining, result.Maximum)
		if target.Mode == "daily" {
			result.WithinDaily = dailyRates(from, to, result.WithinBudget)
		}
		for _, d := range best.Forecast.Days {
			if d.Closing < 0 {
				return RoomLimit{}, ErrChange
			}
			if d.DebitFirstGap > 0 && result.DebitRisk == nil {
				result.DebitRisk = &Deadline{Date: d.Date, Additional: d.DebitFirstGap}
			}
		}
		return result, nil
	}

	r.RoomLimit, e = calc()
	if e != nil {
		return SpendingRoom{}, e
	}
	if len(estimates) > 0 && opts == nil {
		omitEstimatedIncome(base, estimates)
		alternative, err := calc()
		if err != nil {
			return SpendingRoom{}, err
		}
		r.WithoutIncome = &alternative
	}
	return r, nil
}

// previewRoom は同じ家計版で直前に一つだけ照会した予算を再計算する。
func (s Snapshot) previewRoom(id, mode string) (Reply, error) {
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
	condition := "登録済みの入出金で"
	if room.EstimatedIncomes > 0 {
		condition = "見込み入金を含めて"
	}
	alt := room.WithoutIncome
	if mode == "exclude" {
		if alt == nil || !alt.Feasible {
			r.Text = "見込み入金を除いた上限はありません。入金予定と補填期限を確認してください。"
			return r, nil
		}
		room.RoomLimit = *alt
		condition = "見込み入金を除いて"
	} else if mode == "" && alt != nil && alt.Feasible && alt.Maximum != room.Maximum {
		r.Text = "見込み入金を含む上限と除いた上限のどちらで試算しますか？"
		r.Rooms = []SpendingRoom{room}
		r.roomID = id
		return r, nil
	}
	limit := room.Spent + room.Maximum
	r.Sources = append(r.Sources, source("日末残高で見た上限を再計算", room.Category+" ・ "+sourcePeriod(room.Start, room.End), "利用済み額に、他の予算を維持して使える上限を加算。"+condition+room.Through+"まで確認。"))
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
	if mode == "exclude" {
		r.Text += fmt.Sprintf("見込み入金を除くと、%sまでに必要な手取りは現行の%d円から変更後は0円になります。下の残高比較には登録済みの見込み入金を含めます。", room.Through, room.CurrentTotal)
	}
	if limit > room.Limit {
		r.Text += "現在の予算より増額する案です。"
	}
	if room.DebitRisk != nil {
		r.Text += "出金が先なら" + room.DebitRisk.Date + "に一時的な不足が生じます。"
	}
	return r, nil
}
