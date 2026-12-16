// Package consult は本人の家計データの特定の版を参照・試算する。
package consult

import (
	"errors"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Snapshot struct {
	Food                Pantry
	ForecastStart       string
	DefaultPolicies     map[string]string `json:",omitempty"`
	PolicyWindows       []PolicyWindow    `json:",omitempty"`
	Policies            map[string]string
	Purchases           []Purchase
	decisions           map[string]bool
	linked              map[string]string
	Schedule            ScheduleData
	AsOf, BalanceSource string
	Evidence            map[string]Evidence
	Version             string
	Start, End          string
	Anchor              int
	Opening             int64
	Facts               []Fact
	Budgets             []Budget
}

type Fact domain.Fact
type Budget domain.Budget
type Change domain.Change

type FundingSummary struct {
	Coverage
	EstimatedIncomes int
}

type Scenario struct {
	WithoutIncome *Coverage       `json:",omitempty"`
	Unknown       *RoomUnknown    `json:",omitempty"`
	Funding       *FundingSummary `json:",omitempty"`
	Forecast      forecast.Report
	Undated       map[string]int64
}

type Comparison struct {
	Daily             *DailyConversion `json:",omitempty"`
	Impact            Impact
	Differences       []Difference
	Version           string
	Required          forecast.Report
	Current, Proposed Scenario
}

var ErrChange = domain.ErrChange

func dates(start, end string) (time.Time, time.Time, error) { return domain.Dates(start, end) }
func distributeDaily(from, to time.Time, remaining int64, post func(string, int64)) {
	domain.DistributeDaily(from, to, remaining, post)
}

func (s Snapshot) projectionWindow() domain.Window {
	return domain.Window{Start: s.since(), End: s.End, Anchor: s.Anchor, Opening: s.Opening, Rebased: s.ForecastStart != ""}
}

func (s Snapshot) projectionEntries() []domain.Entry {
	entries := make([]domain.Entry, len(s.Facts))
	for i, f := range s.Facts {
		entries[i] = domain.Entry{Fact: domain.Fact(f), Included: s.Evidence[f.ID].Included, Linked: s.linked[f.ID] != ""}
	}
	return entries
}

func (s Snapshot) required(base []forecast.Event) (forecast.Report, error) {
	return application.Required(s.projectionWindow(), base)
}

func (s Snapshot) base() ([]forecast.Event, error) {
	if s.Version == "" {
		return nil, errors.New("版がありません")
	}
	if len(s.Food.Lots)+len(s.Food.Meals) > 0 {
		if _, _, err := s.stock(); err != nil {
			return nil, err
		}
	}
	if err := s.validatePurchases(); err != nil {
		return nil, err
	}
	if err := s.validateBasis(); err != nil {
		return nil, err
	}
	return domain.Events(s.projectionEntries())
}

func (s Snapshot) projectionBudgets() []domain.Budget {
	budgets := make([]domain.Budget, len(s.Budgets))
	for i, b := range s.Budgets {
		budgets[i] = domain.Budget(b)
	}
	return budgets
}

func (s Snapshot) scenario(base []forecast.Event, changes []Change, record func(Budget, string, int64)) (Scenario, error) {

	budgets := s.projectionBudgets()
	trial := make([]domain.Change, len(changes))
	for i, c := range changes {
		trial[i] = domain.Change(c)
	}
	var observe func(domain.Budget, string, int64)
	if record != nil {
		observe = func(b domain.Budget, date string, n int64) { record(Budget(b), date, n) }
	}
	report, undated, err := application.Project(s.projectionWindow(), base, budgets, trial, observe)
	return Scenario{Forecast: report, Undated: undated}, err
}

func (s Snapshot) explain(r forecast.Report) { s.projectionWindow().Explain(s.projectionEntries(), r) }

// Compare は基準日から同じ期間で3案を計算する。元データに書き込まない。
func (s Snapshot) Compare(changes []Change) (Comparison, error) {
	return s.compareWith(s, changes)
}

// 変更案だけに適用した配分を現行の見通しに混ぜない。
func (s Snapshot) compareWith(trial Snapshot, changes []Change) (Comparison, error) {
	events, err := s.base()
	if err != nil {
		return Comparison{}, err
	}
	required, err := s.required(events)
	if err != nil {
		return Comparison{}, err
	}
	current, err := s.scenario(events, nil, nil)
	if err != nil {
		return Comparison{}, err
	}
	proposed, err := trial.scenario(events, changes, nil)
	if err != nil {
		return Comparison{}, err
	}
	s.explain(required)
	s.explain(current.Forecast)
	s.explain(proposed.Forecast)
	result := Comparison{Differences: s.differences(changes), Version: s.Version, Required: required, Current: current, Proposed: proposed}
	result.Impact = s.impact(result)
	// 見込み入金がない側は通常の集計と同じ。未記録の旧形式とは区別する。
	result.Current.WithoutIncome = &result.Impact.Current
	result.Proposed.WithoutIncome = &result.Impact.Proposed
	if result.Impact.EstimatedIncomes > 0 {
		// 通常の試算が終わったので、この呼び出し専用のイベントを再利用する。
		omitEstimatedIncome(events, s.estimatedIncome(s.since(), s.End, ""))
		a, err := s.scenario(events, nil, nil)
		if err != nil {
			return Comparison{}, err
		}
		without := summarizeFunding(a.Forecast, "")
		currentOnly := planCoverage(without)
		result.Current.WithoutIncome = &currentOnly
		result.Proposed.WithoutIncome = &currentOnly
		if len(changes) > 0 {
			b, err := trial.scenario(events, changes, nil)
			if err != nil {
				return Comparison{}, err
			}
			proposal := summarizeFunding(b.Forecast, "")
			result.Impact.WithoutIncome = &CoveragePair{Current: currentOnly, Proposed: planCoverage(proposal)}
			result.Impact.FirstIncreaseWithoutIncome = firstFundingIncrease(without, proposal)
			result.Proposed.WithoutIncome = &result.Impact.WithoutIncome.Proposed
		}
	}
	result.Current.Unknown, result.Proposed.Unknown = &result.Impact.Unknown, &result.Impact.Unknown
	result.Current.Funding = &FundingSummary{result.Impact.Current, result.Impact.EstimatedIncomes}
	result.Proposed.Funding = &FundingSummary{result.Impact.Proposed, result.Impact.EstimatedIncomes}
	return result, nil
}
