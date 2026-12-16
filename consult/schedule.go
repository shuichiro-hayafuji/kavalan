package consult

import (
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Series = domain.Series
type Adjustment = domain.Adjustment
type Occurrence = domain.Occurrence
type Bill = domain.Bill
type Allocation = domain.BillAllocation

type Schedule struct {
	Lines []Allocation
	Rows  []Candidate
}

var ErrSchedule = domain.ErrSchedule

func month(t time.Time) time.Time            { return domain.Month(t) }
func clamped(m time.Time, day int) time.Time { return domain.Clamped(m, day) }

// BuildSchedule は本人が確認する候補を生成する。請求に含まれる額が不明なら
// 同じカードの同じ支払月の行を保留し、自動で確定しない。
func BuildSchedule(start, end string, rules []Series, bills []Bill) (Schedule, error) {
	from, to, err := dates(start, end)
	if err != nil {
		return Schedule{}, err
	}
	return buildSchedule(from, to, rules, bills)
}

// 予測の上限は1年。過去の照合や利用日を含む記録は別に保持する。
func (s Snapshot) scheduleFor(data ScheduleData) (Schedule, error) {
	_, to, e := dates(s.since(), s.End)
	from, err := time.Parse(time.DateOnly, s.Start)
	if e != nil || err != nil || s.Start > s.since() || to.After(from.AddDate(10, 0, 0)) {
		return Schedule{}, ErrSchedule
	}
	return buildSchedule(from, to, data.Rules, data.Bills)
}

func buildSchedule(from, to time.Time, rules []Series, bills []Bill) (Schedule, error) {
	lines, err := domain.AllocateBills(from, to, rules, bills)
	if err != nil {
		return Schedule{}, err
	}
	out := Schedule{Lines: lines}
	for _, b := range bills {
		k := b.Card + "/" + b.Payment[:7]
		value := -b.Amount
		confidence := "estimated"
		if b.Confirmed {
			confidence = "confirmed"
		}
		out.Rows = append(out.Rows, Candidate{Fact: Fact{ID: "bill/" + k, Category: b.Card + " 請求", Date: b.Payment, Yen: &value, Confidence: confidence}, Evidence: Evidence{Source: "カード別請求"}})
	}
	for _, line := range lines {
		if line.Remaining == 0 {
			continue
		}
		value := line.Remaining
		confidence := "estimated"
		source := "利用日 " + line.Use
		if line.Card != "" {
			source += " ・ " + line.Card
		}
		if line.Review {
			confidence = "unknown"
			source += " ・ 請求への包含を要確認"
		}
		out.Rows = append(out.Rows, Candidate{Fact: Fact{ID: "series/" + line.Key, Category: line.Category, Date: line.Payment, Yen: &value, Confidence: confidence}, Evidence: Evidence{Source: source}})
	}
	return out, nil
}

type BillRevision = domain.BillRevision

type ScheduleData struct {
	BillHistory      map[string]BillRevision `json:",omitempty"`
	PostponementFees map[string]int64        `json:",omitempty"`
	Origins          []BundleOrigin          `json:",omitempty"`
	MonthlySources   map[string]string       `json:",omitempty"`
	BundleLinks      []BundleLink            `json:",omitempty"`
	InvoiceCards     map[string]string       `json:",omitempty"`
	CardAliases      map[string]string       `json:",omitempty"`
	Monthly          map[string]string       `json:",omitempty"`
	Rules            []Series
	Bills            []Bill
}

func (v ScheduleData) clone() ScheduleData {
	v.BillHistory = maps.Clone(v.BillHistory)
	v.PostponementFees = maps.Clone(v.PostponementFees)
	v.InvoiceCards = maps.Clone(v.InvoiceCards)
	v.CardAliases = maps.Clone(v.CardAliases)
	v.Monthly = maps.Clone(v.Monthly)
	v.Origins = slices.Clone(v.Origins)
	for i := range v.Origins {
		v.Origins[i].Parts = slices.Clone(v.Origins[i].Parts)
	}
	v.MonthlySources = maps.Clone(v.MonthlySources)
	v.BundleLinks = slices.Clone(v.BundleLinks)
	v.Rules = slices.Clone(v.Rules)
	v.Bills = slices.Clone(v.Bills)
	for i, r := range v.Rules {
		v.Rules[i].ByMonth = maps.Clone(r.ByMonth)
		changes := maps.Clone(r.Exceptions)
		for key, c := range changes {
			if c.Yen != nil {
				n := *c.Yen
				c.Yen = &n
				changes[key] = c
			}
		}
		v.Rules[i].Exceptions = changes
	}
	for i, b := range v.Bills {
		v.Bills[i].Included = maps.Clone(b.Included)
	}
	return v
}

// SinglePayment は選択した回の入出金日と正の総額だけを受け取る。
type SinglePayment struct {
	Key, Payment string
	Amount       int64
}

type SingleDifference struct{ Before, After Allocation }

type ScheduleInput struct {
	Postpone      *Postpone         `json:",omitempty"`
	IncomeChoices map[string]string `json:",omitempty"`
	origins       []BundleOrigin
	sources       map[string]string
	reuse         map[string]string
	bundles       map[string]string
	overlapToken  string
	Single        *SinglePayment
	StatementKey  string
	InvoiceSource *InvoiceSource
	monthly       map[string]string
	Assignments   []Assignment
	Decisions     []Decision
	Version       string
	Rules         []Series
	Bills         []Bill
}
type ScheduleChange struct {
	ID            string
	Before, After *Fact
}
type BillDifference struct {
	ReleasedFee   int64 `json:",omitempty"`
	Card, Month   string
	Before, After *Bill
	Delta         int64
}

type ScheduleReview struct {
	InvoicePayments              map[string][]BundlePayment `json:",omitempty"`
	Postponed                    *Postponed                 `json:",omitempty"`
	IncomeOverlaps               []IncomeOverlap            `json:",omitempty"`
	Bundles                      []BundleHistory            `json:",omitempty"`
	Reused                       []BundleLink               `json:",omitempty"`
	Overlap                      *BundleOverlap             `json:",omitempty"`
	Single                       *SingleDifference          `json:",omitempty"`
	MatchedIncome, MatchedDebits []Pair                     `json:",omitempty"`
	Assigned, Unresolved         []CardPurchase
	Pairs                        []Pair
	BillDifferences              []BillDifference
	ID, Version                  string
	Schedule                     Schedule
	Changes                      []ScheduleChange
	Before, After                Scenario
}

// ReviewSchedule は対象の利用月を再展開し、請求と内訳の片側だけを反映しない。
func (b *Book) ReviewSchedule(in ScheduleInput) (ScheduleReview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := clone(b.state)
	if s.Version != in.Version {
		return ScheduleReview{}, ErrStale
	}
	var postponed *Postponed
	if q := in.Postpone; q != nil {
		if in.Single != nil || len(in.Bills)+len(in.Rules)+len(in.Assignments)+len(in.monthly)+len(in.IncomeChoices) != 0 || in.StatementKey != "" || in.InvoiceSource != nil {
			return ScheduleReview{}, ErrSchedule
		}
		var e error
		in.Bills, postponed, e = s.postpone(*q)
		if e != nil {
			return ScheduleReview{}, e
		}
		for _, d := range in.Decisions {
			if d.Scheduled != q.From && d.Scheduled != q.To {
				return ScheduleReview{}, ErrSchedule
			}
		}
	}
	var single *SingleDifference
	if q := in.Single; q != nil {
		if len(in.Rules)+len(in.Bills)+len(in.Assignments)+len(in.monthly) != 0 || in.StatementKey != "" || in.InvoiceSource != nil || q.Amount <= 0 || q.Amount > 999999999 {
			return ScheduleReview{}, ErrSchedule
		}
		for _, decision := range in.Decisions {
			if decision.Scheduled != "series/"+q.Key {
				return ScheduleReview{}, ErrSchedule
			}
		}
		date, e := time.Parse(time.DateOnly, q.Payment)
		if e != nil {
			return ScheduleReview{}, ErrSchedule
		}
		candidate, e := s.adjustOne(q.Key, date.Format("2006年1月"), date.Format("2"), q.Amount)
		if e != nil || candidate.Rule == nil {
			return ScheduleReview{}, ErrSchedule
		}
		in.Rules = []Series{*candidate.Rule}
		single = &SingleDifference{Before: *candidate.Before, After: *candidate.After}
	}
	if len(in.Rules)+len(in.Bills)+len(in.monthly) == 0 || len(in.Rules)+len(in.Bills) > 1000 {
		return ScheduleReview{}, ErrSchedule
	}
	// カードの一部の月だけ更新しても既存の請求と他のルールを保持する。
	receipt, err := b.validateStatement(in.StatementKey, in.InvoiceSource, nil)
	if err != nil {
		return ScheduleReview{}, err
	}
	merged := s.Schedule
	if in.InvoiceSource != nil {
		if err := merged.linkInvoice(in); err != nil {
			return ScheduleReview{}, err
		}
	}
	if len(in.monthly) > 0 {
		if merged.Monthly == nil {
			merged.Monthly = map[string]string{}
		}
		maps.Copy(merged.Monthly, in.monthly)
		if len(merged.Monthly) > 2000 {
			return ScheduleReview{}, ErrLimit
		}
	}
	items, err := (domain.ScheduleItems{Rules: merged.Rules, Bills: merged.Bills}).Merge(domain.ScheduleItems{Rules: in.Rules, Bills: in.Bills})
	if err != nil {
		return ScheduleReview{}, err
	}
	merged.Rules, merged.Bills = items.Rules, items.Bills
	old, err := s.scheduleFor(b.state.Schedule)
	if err != nil {
		return ScheduleReview{}, err
	}
	plan, err := s.scheduleFor(merged)
	if err != nil {
		return ScheduleReview{}, err
	}
	before, err := b.state.Compare(nil)
	if err != nil {
		return ScheduleReview{}, err
	}
	review := ScheduleReview{Version: s.Version, Schedule: plan, Before: before.Current}
	pending, err := b.state.checkIncome(in, &merged, old, &review)
	if err != nil {
		return ScheduleReview{}, err
	}
	if pending {
		return review, nil
	}
	plan = review.Schedule
	if len(in.bundles) > 0 || len(in.reuse) > 0 {
		overlap, err := s.bundleOverlap(in, plan.Lines)
		if err != nil {
			return ScheduleReview{}, err
		}
		if overlap != nil && overlap.Token != in.overlapToken {
			review.Overlap = overlap
			review.After = review.Before
			return review, nil
		}
		if len(in.reuse) > 0 {
			review.Reused, err = merged.reuseParts(in.reuse, overlap)
			if err != nil {
				return ScheduleReview{}, err
			}
			plan, err = s.scheduleFor(merged)
			if err != nil {
				return ScheduleReview{}, err
			}
			review.Schedule = plan
		}
	}
	for _, rule := range in.Rules {
		if rule.Card != "" {
			delete(merged.MonthlySources, rule.ID)
		}
		if source := in.sources[rule.ID]; source != "" && in.reuse[rule.ID] == "" {
			if merged.MonthlySources == nil {
				merged.MonthlySources = map[string]string{}
			}
			merged.MonthlySources[rule.ID] = source
		}
	}
	merged.Origins = append(merged.Origins, in.origins...)
	if len(in.Rules) > 0 {
		review.Bundles, err = s.bundleHistory(merged, plan.Lines, in.Rules)
		if err != nil {
			return ScheduleReview{}, err
		}
	}
	for _, change := range domain.CompareBills(b.state.Schedule.clone().Bills, merged.Bills, postponed != nil) {
		bill := change.After
		key := bill.Key()
		delta := BillDifference{Card: bill.Card, Month: bill.Payment[:7], Before: change.Before, After: &bill, Delta: change.Delta}
		if change.ReleaseFee {
			delta.ReleasedFee = merged.PostponementFees[key]
			delete(merged.PostponementFees, key)
			if len(merged.PostponementFees) == 0 {
				merged.PostponementFees = nil
			}
		}
		if merged.BillHistory == nil {
			merged.BillHistory = map[string]BillRevision{}
		}
		merged.BillHistory[key] = change.Revision
		review.BillDifferences = append(review.BillDifferences, delta)
	}
	review.Changes, err = s.replaceScheduled(old.Rows, plan.Rows)
	if err != nil {
		return ScheduleReview{}, err
	}
	if single != nil {
		if len(review.Changes) != 1 || review.Changes[0].ID != "series/"+single.Before.Key || review.Changes[0].Before == nil || review.Changes[0].After == nil {
			return ScheduleReview{}, ErrSchedule
		}
		review.Single = single
	}
	s.Schedule = merged
	if postponed != nil {
		review.Postponed = postponed
	} else if err := s.assign(in, &review); err != nil {
		return ScheduleReview{}, err
	}
	if len(review.Unresolved) > 0 {
		return review, nil
	}
	var e error
	touched := map[string]bool{}
	for _, change := range review.Changes {
		touched[change.ID] = true
	}
	review.Pairs, e = s.reconcileRows(in.Decisions, touched)
	if e != nil {
		return ScheduleReview{}, e
	}
	if len(review.Pairs) > 0 {
		return review, nil
	}
	review.MatchedIncome, review.MatchedDebits = s.matchedPayments(touched)
	after, err := s.Compare(nil)
	if err != nil {
		return ScheduleReview{}, err
	}
	review.After = after.Current
	review.InvoicePayments = invoicePayments(merged.Bills)
	if postponed != nil {
		matched := s.linked[in.Postpone.From] != "" || s.linked[in.Postpone.To] != ""
		postponed.Impact = &PostponeImpact{Through: s.End, Matched: matched,
			Planned:  postponed.compare(before.Current.Forecast, after.Current.Forecast, matched),
			Required: postponed.compare(before.Required, after.Required, matched)}
	}
	if len(review.Assigned) == 0 && reflect.DeepEqual(merged, b.state.Schedule) && maps.Equal(s.linked, b.state.linked) {
		return review, nil
	}
	review.ID, err = b.stageStatement(s, len(review.Changes), receipt)
	return review, err
}

func (s *Snapshot) replaceScheduled(old, next []Candidate) ([]ScheduleChange, error) {
	rows := func(candidates []Candidate) []domain.SourcedFact {
		result := make([]domain.SourcedFact, len(candidates))
		for i, c := range candidates {
			result[i] = domain.SourcedFact{Fact: domain.Fact(c.Fact), Source: c.Evidence.Source}
		}
		return result
	}
	current := make([]domain.SourcedFact, len(s.Facts))
	for i, f := range s.Facts {
		evidence := s.Evidence[f.ID]
		current[i] = domain.SourcedFact{Fact: domain.Fact(f), Source: evidence.Source, Included: evidence.Included}
	}
	update, err := application.ReplaceScheduled(current, rows(old), rows(next))
	if err != nil {
		return nil, err
	}
	for _, r := range old {
		delete(s.Evidence, r.Fact.ID)
	}
	if s.Evidence == nil {
		s.Evidence = map[string]Evidence{}
	}
	s.Facts = make([]Fact, 0, len(update.Unmanaged)+len(update.Scheduled))
	for _, f := range update.Unmanaged {
		s.Facts = append(s.Facts, Fact(f))
	}
	for _, r := range update.Scheduled {
		s.Facts = append(s.Facts, Fact(r.Fact))
		s.Evidence[r.ID] = Evidence{Source: r.Source, Included: r.Included}
	}
	var changes []ScheduleChange
	for _, c := range update.Changes {
		changes = append(changes, ScheduleChange{ID: c.ID, Before: (*Fact)(c.Before), After: (*Fact)(c.After)})
	}
	return changes, nil
}
