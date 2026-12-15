package consult

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// Deferral は未消化の生活費から指定額を取り分け、指定日にまとめて引き落とす仮定。
type Deferral struct {
	BudgetID, Payment string
	Amount, Fee       int64
}

type IncomeDelay struct {
	FactID, Date string
	Exclude      bool
}
type DelayedIncome struct {
	IncomeDelay
	Category, Original string
}

type FundingRequest struct {
	IncludeAwaitingExpenses bool       `json:",omitempty"`
	TrialNet                *int64     `json:",omitempty"`
	PendingScope            *CardMonth `json:",omitempty"`
	SeparatePendingCards    bool
	ExcludeEstimatedIncome  bool
	Delays                  []IncomeDelay
	Version, AvailableFrom  string
	Moves                   []Deferral
}

func (s Snapshot) estimatedIncome(start, end, category string) []Fact {
	var out []Fact
	for _, f := range s.Facts {
		if f.Confidence == "estimated" && f.Yen != nil && *f.Yen > 0 && f.Date >= start && f.Date >= s.since() && f.Date <= end && s.linked[f.ID] == "" && !s.Evidence[f.ID].Included && (category == "" || f.Category == category) {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

type Deadline struct {
	Date                   string
	Additional, Cumulative int64
}
type FundingPeriod struct {
	forecast.Period
	Closing, Cumulative int64
}
type FundingPlan struct {
	Periods                []FundingPeriod
	Deadlines              []Deadline
	DebitRisks             []Deadline
	Total, BeforeAvailable int64
}

// FundingIncrease は同じ予測期間で、変更後の累計が初めて上回る日を示す。
type FundingIncrease struct {
	Date                     string
	Current, Proposed, Extra int64
}

func firstFundingIncrease(current, proposed FundingPlan) *FundingIncrease {
	var previous int64
	i := 0
	for _, due := range proposed.Deadlines {
		for i < len(current.Deadlines) && current.Deadlines[i].Date <= due.Date {
			previous = current.Deadlines[i].Cumulative
			i++
		}
		if due.Cumulative > previous {
			return &FundingIncrease{Date: due.Date, Current: previous, Proposed: due.Cumulative, Extra: due.Cumulative - previous}
		}
	}
	return nil
}

type FundingResult struct {
	IncludeAwaitingExpenses         bool              `json:",omitempty"`
	AvailableUntil                  string            `json:",omitempty"`
	Through                         string            `json:",omitempty"`
	MoveCategories                  map[string]string `json:",omitempty"`
	CardRelief                      []ReliefWindow    `json:",omitempty"`
	FirstIncrease                   *FundingIncrease  `json:",omitempty"`
	UnknownFacts                    int
	Unknown                         RoomUnknown
	CurrentUndated, ProposedUndated int
	BudgetPreview                   bool       `json:",omitempty"`
	HeldTrial                       *int64     `json:",omitempty"`
	DistinctTrial                   bool       `json:",omitempty"`
	TrialNet                        *int64     `json:",omitempty"`
	PendingScope                    *CardMonth `json:",omitempty"`
	SeparatePendingCards            bool
	PendingCount                    int
	PendingAmount                   int64
	ExcludeEstimatedIncome          bool
	ExcludedCount                   int
	Delays                          []DelayedIncome
	Version, AvailableFrom          string
	Moves                           []Deferral
	Current, Proposed               FundingPlan
}

func summarizeFunding(r forecast.Report, available string) FundingPlan {
	plan := FundingPlan{}
	i := 0
	for _, p := range r.Periods {
		period := FundingPeriod{Period: p}
		for i < len(r.Days) && r.Days[i].Date <= p.End {
			d := r.Days[i]
			i++
			if d.DebitFirstGap > 0 {
				plan.DebitRisks = append(plan.DebitRisks, Deadline{Date: d.Date, Additional: d.DebitFirstGap})
			}
			if d.Additional > 0 {
				plan.Total += d.Additional
				plan.Deadlines = append(plan.Deadlines, Deadline{d.Date, d.Additional, plan.Total})
				if d.Date < available {
					plan.BeforeAvailable = plan.Total
				}
			}
			period.Closing = d.Closing
		}
		period.Cumulative = plan.Total
		plan.Periods = append(plan.Periods, period)
	}
	return plan
}

// Funding は実際の決済・収入登録や予算変更をせず、同じ基準版から両案を計算する。
func (s Snapshot) Funding(q FundingRequest) (FundingResult, error) {
	return s.funding(q, false)
}

// 日付変更後に重なる入金と、変更前から同日同額だった入金を確認する。
// 試算から除外した見込み入金は重複しない。開始日の基準残高に含まれた入金は確認する。
func (s Snapshot) overlapsTrial(events []forecast.Event, date string, net int64) bool {
	counted := map[string]bool{}
	for _, event := range events {
		if event.Yen == nil || *event.Yen != net {
			continue
		}
		if event.Date == date {
			return true
		}
		counted[event.ID] = true
	}
	for _, f := range s.Facts {
		if f.Date == date && f.Yen != nil && *f.Yen == net && (s.Evidence[f.ID].Included || counted["fact/"+s.paymentID(f.ID)]) {
			return true
		}
	}
	return false
}

func (s Snapshot) validPendingScope(scope *CardMonth) bool {
	if scope == nil {
		return true
	}
	_, err := time.Parse("2006-01", scope.Month)
	return err == nil && strings.TrimSpace(scope.Card) != "" && len(s.since()) >= 7 && len(s.End) >= 7 && scope.Month >= s.since()[:7] && scope.Month <= s.End[:7]
}

func (s Snapshot) funding(q FundingRequest, distinct bool) (FundingResult, error) {
	if s.Version != q.Version {
		return FundingResult{}, ErrStale
	}
	if q.IncludeAwaitingExpenses && (q.SeparatePendingCards || q.PendingScope != nil) {
		return FundingResult{}, ErrChange
	}
	if q.PendingScope != nil && (!q.SeparatePendingCards || !s.validPendingScope(q.PendingScope)) {
		return FundingResult{}, ErrChange
	}
	if q.AvailableFrom != "" {
		if _, e := time.Parse(time.DateOnly, q.AvailableFrom); e != nil {
			return FundingResult{}, ErrChange
		}
	}
	if q.TrialNet != nil && (q.AvailableFrom < s.since() || q.AvailableFrom > s.End || *q.TrialNet <= 0 || *q.TrialNet > 999999999) {
		return FundingResult{}, ErrChange
	}
	if distinct && q.TrialNet == nil {
		return FundingResult{}, ErrChange
	}
	if q.ExcludeEstimatedIncome && len(q.Delays) > 0 {
		return FundingResult{}, ErrChange
	}
	if len(q.Moves)+len(q.Delays) > 100 {
		return FundingResult{}, ErrLimit
	}
	base, e := s.base()
	if e != nil {
		return FundingResult{}, e
	}
	before, e := s.scenario(base, nil, nil)
	if e != nil {
		return FundingResult{}, e
	}
	result := FundingResult{SeparatePendingCards: q.SeparatePendingCards, ExcludeEstimatedIncome: q.ExcludeEstimatedIncome, Version: q.Version, AvailableFrom: q.AvailableFrom, Moves: q.Moves}
	result.IncludeAwaitingExpenses = q.IncludeAwaitingExpenses
	if q.SeparatePendingCards || q.IncludeAwaitingExpenses {
		if q.PendingScope != nil {
			scope := *q.PendingScope
			result.PendingScope = &scope
		}
		result.PendingCount, result.PendingAmount, e = s.pendingExpenseTotals(base, q.IncludeAwaitingExpenses, q.PendingScope, nil)
		if e != nil {
			return FundingResult{}, e
		}
	}
	delays, excluded, e := s.applyIncomeTiming(base, q)
	if e != nil {
		return FundingResult{}, e
	}
	base, e = s.applyTrial(base, q, distinct, &result)
	if e != nil {
		return FundingResult{}, e
	}
	var withoutMoves FundingPlan
	if len(q.Moves) > 0 {
		unchanged, err := s.scenario(base, nil, nil)
		if err != nil {
			return FundingResult{}, err
		}
		withoutMoves = summarizeFunding(unchanged.Forecast, q.AvailableFrom)
	}
	base, changes, e := s.applyMoves(base, q.Moves, &result)
	if e != nil {
		return FundingResult{}, e
	}
	after, e := s.scenario(base, changes, nil)
	if e != nil {
		return FundingResult{}, ErrChange
	}
	result.ExcludedCount = excluded
	result.Delays = delays
	result.UnknownFacts, result.Unknown = s.unknownCounts()
	result.CurrentUndated, result.ProposedUndated = len(before.Undated), len(after.Undated)
	result.Current = summarizeFunding(before.Forecast, q.AvailableFrom)
	result.Proposed = summarizeFunding(after.Forecast, q.AvailableFrom)
	if len(q.Moves) > 0 {
		result.CardRelief = reliefWindows(withoutMoves, result.Proposed)
	}
	result.FirstIncrease = firstFundingIncrease(result.Current, result.Proposed)
	return result, nil
}

func (s Snapshot) applyTrial(base []forecast.Event, q FundingRequest, distinct bool, result *FundingResult) ([]forecast.Event, error) {
	// 実際の入金を選ぶ処理が終わってから、仮の手取りを一度だけ加える。
	if q.TrialNet != nil {
		net := *q.TrialNet
		overlap := s.overlapsTrial(base, q.AvailableFrom, net)
		if distinct && !overlap {
			return nil, ErrChange
		}
		if overlap && !distinct {
			result.HeldTrial = &net
		} else {
			result.DistinctTrial = distinct
			result.TrialNet = &net
			base = append(base, forecast.Event{ID: "trial/net", Date: q.AvailableFrom, Yen: &net})
		}
	}
	return base, nil
}

// 予算の比較・カードへの振替・手動の試算で同じ入金条件を使う。
func (s Snapshot) applyIncomeTiming(base []forecast.Event, q FundingRequest) ([]DelayedIncome, int, error) {
	if q.ExcludeEstimatedIncome && len(q.Delays) > 0 {
		return nil, 0, ErrChange
	}
	if len(q.Delays)+len(q.Moves) > 100 {
		return nil, 0, ErrLimit
	}
	var delays []DelayedIncome
	excluded := 0
	if q.ExcludeEstimatedIncome {
		excluded = omitEstimatedIncome(base, s.estimatedIncome(s.since(), s.End, ""))
	} else if len(q.Delays) > 0 {
		candidates := map[string]Fact{}
		for _, f := range s.estimatedIncome(s.since(), s.End, "") {
			candidates[f.ID] = f
		}
		indices := map[string]int{}
		for i, e := range base {
			indices[e.ID] = i
		}
		for _, delay := range q.Delays {
			f, ok := candidates[delay.FactID]
			idx, inBase := indices["fact/"+delay.FactID]
			if !ok || !inBase {
				return nil, 0, ErrChange
			}
			delete(candidates, delay.FactID)
			if delay.Exclude {
				if delay.Date != "" {
					return nil, 0, ErrChange
				}
				base[idx].Yen = nil
			} else {
				if _, err := time.Parse(time.DateOnly, delay.Date); err != nil || delay.Date <= f.Date || delay.Date > s.End {
					return nil, 0, ErrChange
				}
				base[idx].Date = delay.Date
			}
			delays = append(delays, DelayedIncome{delay, f.Category, f.Date})
		}
	}

	return delays, excluded, nil
}

func (s Snapshot) applyMoves(base []forecast.Event, moves []Deferral, result *FundingResult) ([]forecast.Event, []Change, error) {
	if len(moves) == 0 {
		return base, nil, nil
	}
	result.MoveCategories = make(map[string]string)
	budgets := map[string]Budget{}
	for _, b := range s.Budgets {
		budgets[b.ID] = b
	}
	var changes []Change
	for _, m := range moves {
		b, ok := budgets[m.BudgetID]
		if !ok || b.End < s.since() || b.Start > s.End || m.Amount <= 0 || m.Amount > b.Limit-b.Spent || m.Fee < 0 || m.Fee > math.MaxInt64-m.Amount {
			return nil, nil, ErrChange
		}
		result.MoveCategories[m.BudgetID] = b.Category
		delete(budgets, m.BudgetID)
		last := b.End
		if b.Mode == "dated" {
			last = b.Payment
			if s.ForecastStart != "" {
				last = max(last, s.since())
			}
		} else if b.Mode != "daily" && b.Mode != "hold" {
			return nil, nil, ErrChange
		}
		if _, e := time.Parse(time.DateOnly, m.Payment); e != nil || last < s.since() || m.Payment <= last || m.Payment > s.End {
			return nil, nil, ErrChange
		}
		limit := b.Limit - m.Amount
		changes = append(changes, Change{b.ID, &limit})
		debit := -(m.Amount + m.Fee)
		base = append(base, forecast.Event{ID: "hypothesis/" + b.ID, Date: m.Payment, Yen: &debit, Budget: true})
	}
	return base, changes, nil
}
