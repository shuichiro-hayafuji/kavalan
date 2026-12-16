package consult

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
)

var errExtend = errors.New("予測期間を延長できません")

// SixPeriods は当期を含む6期間の末日までの延長を指定する。既存の終了日は短縮しない。
type basisRequest struct {
	Rebase
	SixPeriods bool
	Decisions  []Decision
}

type Extension struct {
	Start, End string
	Items      []BalanceItem
	BudgetGaps []BudgetGap
}

type BudgetGap struct{ Category, Start, End string }

// 予算の登録期間の和集合を費目ごとに調べる。使い切った予算も設定済みとして扱う。
func (s Snapshot) budgetGaps() []BudgetGap {
	byCategory := map[string][]Budget{}
	for _, b := range s.Budgets {
		if b.Start <= s.End {
			byCategory[b.Category] = append(byCategory[b.Category], b)
		}
	}
	if len(byCategory) == 0 {
		return []BudgetGap{{Start: s.since(), End: s.End}}
	}
	var gaps []BudgetGap
	for _, category := range slices.Sorted(maps.Keys(byCategory)) {
		rows := byCategory[category]
		slices.SortFunc(rows, func(a, b Budget) int { return strings.Compare(a.Start, b.Start) })
		cursor := s.since()
		for _, b := range rows {
			if b.End < cursor {
				continue
			}
			if cursor < b.Start {
				first, _ := time.Parse(time.DateOnly, b.Start)
				gaps = append(gaps, BudgetGap{category, cursor, first.AddDate(0, 0, -1).Format(time.DateOnly)})
			}
			if b.End >= s.End {
				cursor = ""
				break
			}
			last, _ := time.Parse(time.DateOnly, b.End)
			cursor = last.AddDate(0, 0, 1).Format(time.DateOnly)
		}
		if cursor != "" {
			gaps = append(gaps, BudgetGap{category, cursor, s.End})
		}
	}
	return gaps
}

func (s *Snapshot) extendPeriods(choices []Decision, review *RebaseReview) (*Extension, error) {
	d, err := time.Parse(time.DateOnly, s.since())
	if err != nil || s.Anchor < 1 || s.Anchor > 28 {
		return nil, ErrCandidate
	}
	first := clamped(month(d), s.Anchor)
	if d.Before(first) {
		first = first.AddDate(0, -1, 0)
	}
	end := first.AddDate(0, 6, -1)
	if end.Year() > 9999 {
		return nil, ErrCandidate
	}
	if end.Format(time.DateOnly) <= s.End {
		return nil, nil
	}
	oldEnd, err := time.Parse(time.DateOnly, s.End)
	if err != nil {
		return nil, ErrCandidate
	}
	extra := &Extension{Start: oldEnd.AddDate(0, 0, 1).Format(time.DateOnly), End: end.Format(time.DateOnly)}
	s.End = extra.End
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return nil, err
	}
	existing := map[string]Fact{}
	for _, f := range s.Facts {
		existing[f.ID] = f
	}
	touched := map[string]bool{}
	for _, row := range plan.Rows {
		f := row.Fact
		if old, ok := existing[f.ID]; ok {
			if old.Date != f.Date || old.Category != f.Category || old.Confidence != f.Confidence || old.Yen == nil || *old.Yen != *f.Yen || s.Evidence[f.ID].Source != row.Evidence.Source {
				return nil, ErrConflict
			}
			continue
		}
		if f.Date < extra.Start {
			return nil, ErrConflict
		}
		if s.Evidence == nil {
			s.Evidence = map[string]Evidence{}
		}
		s.Facts = append(s.Facts, f)
		s.Evidence[f.ID] = row.Evidence
		touched[f.ID] = true
	}
	if len(touched) > 0 || len(choices) > 0 {
		review.Pairs, err = s.extensionPairs(choices, touched)
		if err != nil || len(review.Pairs) > 0 {
			return nil, err
		}
		review.MatchedIncome, review.MatchedDebits = s.matchedPayments(touched)
	}
	for _, item := range s.balanceView().Items {
		if item.Date >= extra.Start && !item.Linked {
			extra.Items = append(extra.Items, item)
		}
	}
	slices.SortStableFunc(extra.Items, byBalanceDate)
	extra.BudgetGaps = s.budgetGaps()
	return extra, nil
}

// 今回の延長で提示した候補だけを受け付け、過去の照合判断は変更しない。
func (s *Snapshot) extensionPairs(choices []Decision, touched map[string]bool) ([]Pair, error) {
	if len(choices) == 0 {
		return s.reconcileRows(nil, touched)
	}
	probe := clone(*s)
	pairs, err := probe.reconcileRows(nil, touched)
	if err != nil {
		return nil, err
	}
	if len(choices) != len(pairs) {
		return nil, ErrCandidate
	}
	allowed := map[[2]string]bool{}
	for _, pair := range pairs {
		allowed[[2]string{pair.CSV.ID, pair.Scheduled.ID}] = pair.CanLink
	}
	for _, d := range choices {
		key := [2]string{d.CSV, d.Scheduled}
		can, ok := allowed[key]
		if !ok || !can && d.Choice == "same" {
			return nil, ErrCandidate
		}
		delete(allowed, key)
	}
	return s.reconcileRows(choices, touched)
}
