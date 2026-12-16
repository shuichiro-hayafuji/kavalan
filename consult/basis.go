package consult

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

func (s Snapshot) since() string {
	if s.ForecastStart != "" {
		return s.ForecastStart
	}
	return s.Start
}

type ForecastWindow = application.ForecastWindow

func (s Snapshot) Window() ForecastWindow {
	return ForecastWindow{Version: s.Version, Start: s.since(), End: s.End}
}

type BalanceItem struct {
	Fact
	Evidence Evidence
	Linked   bool
}
type BalanceView struct {
	Version, Start, End string
	Balance             Balance
	Items               []BalanceItem
}
type Rebase struct {
	Version string
	Balance Balance
	// 当日の確定明細に対し、反映済みか今後の決済かを本人が指定する。
	Status map[string]string
}
type RebaseReview struct {
	Pairs, MatchedIncome, MatchedDebits []Pair
	Extension                           *Extension `json:",omitempty"`
	ID, Version                         string
	BeforeBalance, AfterBalance         Balance
	Before, After                       Scenario
	Items, PastPending, PastConfirmed   []BalanceItem
}

func (s Snapshot) balanceView() BalanceView {
	v := BalanceView{Version: s.Version, Start: s.since(), End: s.End, Balance: basis(s)}
	for _, f := range s.Facts {
		if f.Date == "" || f.Date > s.End || f.Date < s.since() {
			continue
		}
		v.Items = append(v.Items, BalanceItem{f, s.Evidence[f.ID], s.linked[f.ID] != ""})
	}
	return v
}

func (b *Book) ReviewBasis(in Rebase) (RebaseReview, error) {
	return b.reviewBasis(basisRequest{Rebase: in})
}
func byBalanceDate(a, b BalanceItem) int { return strings.Compare(a.Date, b.Date) }
func (b *Book) reviewBasis(in basisRequest) (RebaseReview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := clone(b.state)
	if s.Version != in.Version {
		return RebaseReview{}, ErrStale
	}
	t, e := time.Parse(time.RFC3339, in.Balance.AsOf)
	date := t.In(time.FixedZone("JST", 9*3600)).Format(time.DateOnly)
	if e != nil || date < s.since() || date > s.End || in.Balance.Yen == nil || strings.TrimSpace(in.Balance.Source) == "" {
		return RebaseReview{}, ErrCandidate
	}
	before, e := s.Compare(nil)
	if e != nil {
		return RebaseReview{}, e
	}
	r := RebaseReview{Version: s.Version, BeforeBalance: basis(s), AfterBalance: in.Balance, Before: before.Current}
	required, changed := 0, 0
	for _, item := range s.balanceView().Items {
		if item.Date > date || item.Linked {
			continue
		}
		if item.Date < date {
			if item.Confidence != "confirmed" {
				r.PastPending = append(r.PastPending, item)
			} else if !item.Evidence.Included {
				r.PastConfirmed = append(r.PastConfirmed, item)
			}
			continue
		}
		if item.Confidence == "confirmed" {
			required++
			status := in.Status[item.ID]
			if status != "included" && status != "pending" {
				return RebaseReview{}, ErrCandidate
			}
			included := status == "included"
			if included != item.Evidence.Included {
				if s.Evidence == nil {
					s.Evidence = map[string]Evidence{}
				}
				item.Evidence.Included = included
				s.Evidence[item.ID] = item.Evidence
				changed++
			}
		}
		r.Items = append(r.Items, item)
	}
	if len(in.Status) != required {
		return RebaseReview{}, ErrCandidate
	}

	slices.SortStableFunc(r.PastConfirmed, byBalanceDate)
	slices.SortStableFunc(r.PastPending, byBalanceDate)
	s.ForecastStart = date
	s.AsOf, s.BalanceSource, s.Opening = in.Balance.AsOf, in.Balance.Source, *in.Balance.Yen
	if in.SixPeriods {
		r.Extension, e = s.extendPeriods(in.Decisions, &r)
		if e != nil {
			return RebaseReview{}, errors.Join(errExtend, e)
		}
		if len(r.Pairs) > 0 {
			return r, nil
		}
		if r.Extension == nil && len(in.Decisions) > 0 {
			return RebaseReview{}, ErrCandidate
		}
	} else if len(in.Decisions) > 0 {
		return RebaseReview{}, ErrCandidate
	}
	after, e := s.Compare(nil)
	if e != nil {
		return RebaseReview{}, ErrCandidate
	}
	r.After = after.Current
	if reflect.DeepEqual(r.BeforeBalance, r.AfterBalance) && changed == 0 && r.Extension == nil {
		return r, nil
	}
	r.ID, e = b.stage(s, changed+1)
	return r, e
}
