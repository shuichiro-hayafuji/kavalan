package consult

import (
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Deferral domain.Deferral

type IncomeDelay domain.IncomeDelay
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
	for _, f := range s.projectionWindow().EstimatedIncome(s.projectionEntries(), start, end, category) {
		out = append(out, Fact(f))
	}
	return out
}

// 既存のクライアントとGo呼び出し元の型名を維持する。
type Deadline = domain.Deadline
type FundingPeriod = domain.FundingPeriod
type FundingPlan = domain.FundingPlan
type FundingIncrease = domain.FundingIncrease

func firstFundingIncrease(current, proposed FundingPlan) *FundingIncrease {
	return domain.FirstFundingIncrease(current, proposed)
}

func summarizeFunding(r forecast.Report, available string) FundingPlan {
	return domain.Summarize(r, available)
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

// Funding は実際の決済・収入登録や予算変更をせず、同じ基準版から両案を計算する。
func (s Snapshot) Funding(q FundingRequest) (FundingResult, error) {
	return s.funding(q, false)
}

// 日付変更後に重なる入金と、変更前から同日同額だった入金を確認する。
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
	plan, e := s.previewInputs(base, q, distinct, &result)
	if e != nil {
		return FundingResult{}, e
	}
	var withoutMoves FundingPlan
	if len(q.Moves) > 0 {
		unchanged, err := s.scenario(plan.BeforeMoves, nil, nil)
		if err != nil {
			return FundingResult{}, err
		}
		withoutMoves = summarizeFunding(unchanged.Forecast, q.AvailableFrom)
	}
	var changes []Change
	for _, change := range plan.Deferred.Changes {
		changes = append(changes, Change(change))
	}
	after, e := s.scenario(plan.Events, changes, nil)
	if e != nil {
		return FundingResult{}, ErrChange
	}

	result.UnknownFacts, result.Unknown = s.unknownCounts()
	result.CurrentUndated, result.ProposedUndated = len(before.Undated), len(after.Undated)
	result.Current, result.Proposed, result.FirstIncrease = application.CompareFunding(before.Forecast, after.Forecast, q.AvailableFrom)
	if len(q.Moves) > 0 {
		result.CardRelief = reliefWindows(withoutMoves, result.Proposed)
	}
	return result, nil
}

func (s Snapshot) previewInputs(base []forecast.Event, q FundingRequest, distinct bool, result *FundingResult) (application.FundingPreview, error) {
	input := application.FundingInputs{Window: s.projectionWindow(), Entries: s.projectionEntries(), Linked: s.linked, Available: q.AvailableFrom, Trial: q.TrialNet, Distinct: distinct, Exclude: q.ExcludeEstimatedIncome}
	for _, d := range q.Delays {
		input.Delays = append(input.Delays, domain.IncomeDelay(d))
	}
	for _, m := range q.Moves {
		input.Moves = append(input.Moves, domain.Deferral(m))
	}
	if len(q.Moves) > 0 {
		input.Budgets = s.projectionBudgets()
	}
	plan, err := input.Preview(base)
	if err != nil {
		return application.FundingPreview{}, err
	}
	result.ExcludedCount = plan.Excluded
	for _, r := range plan.Delays {
		result.Delays = append(result.Delays, DelayedIncome{IncomeDelay(r.IncomeDelay), r.Category, r.Original})
	}
	result.TrialNet, result.HeldTrial, result.DistinctTrial = plan.Trial, plan.Held, distinct
	result.MoveCategories = plan.Deferred.Categories
	return plan, nil
}
