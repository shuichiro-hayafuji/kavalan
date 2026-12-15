// Package consult は本人の家計データの特定の版を参照・試算する。
package consult

import (
	"errors"
	"fmt"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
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

type Fact struct {
	ID, Category, Date string
	Yen                *int64
	Confidence         string
}

type Budget struct {
	ID, Category, Start, End string
	Limit, Spent             int64
	// daily は残り期間に均等配分、dated は指定日に一括、hold は期首に確保、unknown は未配分。
	Mode, Payment string
}

type Change struct {
	ID    string
	Limit *int64
}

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

var ErrChange = errors.New("予算の変更指定が不正です")

func dates(start, end string) (time.Time, time.Time, error) {
	a, ea := time.Parse(time.DateOnly, start)
	b, eb := time.Parse(time.DateOnly, end)
	if ea != nil || eb != nil || a.After(b) || b.After(a.AddDate(1, 0, 0)) {
		return a, b, errors.New("期間が不正です")
	}
	return a, b, nil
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
	seen := map[string]bool{}
	events := make([]forecast.Event, 0, len(s.Facts))
	for _, f := range s.Facts {
		if seen[f.ID] || f.ID == "" || f.Category == "" {
			return nil, errors.New("入出金の識別情報がありません")
		}
		seen[f.ID] = true
		switch f.Confidence {
		case "confirmed", "estimated":
			if f.Yen == nil || f.Date == "" {
				return nil, errors.New("金額または日付が未確認です")
			}
		case "unknown":
			// 日付と金額が揃っていても、確認待ちの候補は残高に含めない。
			if f.Date != "" {
				f.Yen = nil
			}
		default:
			return nil, errors.New("確度が不正です")
		}
		if s.Evidence[f.ID].Included || s.linked[f.ID] != "" {
			continue
		}
		events = append(events, forecast.Event{ID: "fact/" + f.ID, Date: f.Date, Yen: f.Yen})
	}
	return events, nil
}

func (s Snapshot) scenario(base []forecast.Event, changes []Change, record func(Budget, string, int64)) (Scenario, error) {
	limits := map[string]int64{}
	for _, c := range changes {
		_, dup := limits[c.ID]
		if dup || c.Limit == nil || *c.Limit < 0 {
			return Scenario{}, ErrChange
		}
		limits[c.ID] = *c.Limit
	}
	events := append([]forecast.Event(nil), base...)
	var holds []forecast.Hold
	undated := map[string]int64{}
	seen := map[string]bool{}
	for _, b := range s.Budgets {
		from, to, err := dates(b.Start, b.End)
		if err != nil || b.ID == "" || seen[b.ID] || b.Category == "" || b.Limit < 0 || b.Spent < 0 {
			return Scenario{}, errors.New("予算の入力が不正です")
		}
		seen[b.ID] = true
		if n, ok := limits[b.ID]; ok {
			if b.End < s.since() || b.Start > s.End || n < b.Spent || (b.Mode == "dated" && b.Payment < s.since() && s.ForecastStart == "") {
				return Scenario{}, ErrChange
			}
			b.Limit = n
			delete(limits, b.ID)
		}
		remaining := max(b.Limit-b.Spent, 0)
		post := func(date string, n int64) {
			if n == 0 {
				return
			}
			if record != nil {
				record(b, date, -n)
			}
			v := -n
			events = append(events, forecast.Event{ID: fmt.Sprintf("budget/%s/%s", b.ID, date), Date: date, Yen: &v, Budget: true})
		}
		switch b.Mode {
		case "hold":
			if b.Payment != "" {
				return Scenario{}, errors.New("確保する予算に支払日は指定できません")
			}
			if remaining > 0 && b.End >= s.since() && b.Start <= s.End {
				date := max(b.Start, s.since())
				holds = append(holds, forecast.Hold{Date: date, Yen: remaining})
				if record != nil {
					record(b, date, -remaining)
				}
			}
		case "dated":
			if _, e := time.Parse(time.DateOnly, b.Payment); e != nil || b.Payment < b.Start {
				return Scenario{}, errors.New("支払日が不正です")
			}
			payment := b.Payment
			if s.ForecastStart != "" && payment < s.since() && b.End >= s.since() {
				payment = s.since()
			}
			post(payment, remaining)
		case "daily":
			if b.Payment != "" {
				return Scenario{}, errors.New("日割りと支払日が重複しています")
			}
			if b.End < s.since() || b.Start > s.End {
				continue
			}
			if b.Start < s.since() {
				from, _ = time.Parse(time.DateOnly, s.since())
			}
			distributeDaily(from, to, remaining, post)
		case "unknown":
			if b.Payment != "" {
				return Scenario{}, errors.New("未配分の支払日が指定されています")
			}
			if b.Start <= s.End && b.End >= s.since() && remaining > 0 {
				undated[b.ID] = remaining
			}
		default:
			return Scenario{}, errors.New("配分方法が不正です")
		}
	}
	if len(limits) > 0 {
		return Scenario{}, ErrChange
	}
	report, err := forecast.ProjectWithHolds(s.since(), s.End, s.Anchor, s.Opening, events, holds)
	return Scenario{Forecast: report, Undated: undated}, err
}

func (s Snapshot) explain(r forecast.Report) {
	for _, f := range s.Facts {
		if s.linked[f.ID] != "" {
			r.Excluded["fact/"+f.ID] = "CSVの入出金と照合済み"
			continue
		}
		if s.Evidence[f.ID].Included {
			r.Excluded["fact/"+f.ID] = "基準残高に反映済み"
			continue
		}
		if f.Confidence == "unknown" && f.Yen != nil && f.Date >= s.since() && f.Date <= s.End {
			r.Excluded["fact/"+f.ID] = "確認待ち"
		}
	}
}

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
	required, err := forecast.Project(s.since(), s.End, s.Anchor, s.Opening, events, false)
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

// distributeDaily は日付の早い順に端数を1円ずつ配る。残額がない日も呼び出し元に渡す。
func distributeDaily(from, to time.Time, remaining int64, post func(string, int64)) {
	days := int64(to.Sub(from)/(24*time.Hour)) + 1
	for i := int64(0); i < days; i++ {
		n := remaining / days
		if i < remaining%days {
			n++
		}
		post(from.AddDate(0, 0, int(i)).Format(time.DateOnly), n)
	}
}
