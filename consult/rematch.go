package consult

// SavedMatch は現在も有効な照合結果。残高に含めた行は訂正前後で区別する。
type SavedMatch struct {
	Pair
	Same, CSVIncluded, ScheduledIncluded bool
}
type MatchList struct {
	Version string
	Items   []SavedMatch
}
type MatchChange struct {
	Version string
	Decision
}
type MatchReview struct {
	ID, Version       string
	Original, Updated SavedMatch
	Before, After     Scenario
}

func (s Snapshot) savedMatch(pair Pair, same bool) SavedMatch {
	return SavedMatch{pair, same, s.Evidence[pair.CSV.ID].Included, s.Evidence[pair.Scheduled.ID].Included}
}
func (s Snapshot) savedMatches() (MatchList, error) {
	result := MatchList{Version: s.Version}
	snapshot := clone(s)
	_, err := snapshot.resolvePairs(nil, nil, func(pair Pair, same bool) {
		if _, ok := s.decisions[pairKey(pair.CSV, pair.Scheduled)]; ok {
			result.Items = append(result.Items, s.savedMatch(pair, same))
		}
	})
	return result, err
}

// ReviewMatch は保存済みの判断だけを変更し、明細や予定そのものは書き換えない。
func (b *Book) ReviewMatch(in MatchChange) (MatchReview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := clone(b.state)
	if in.Version != s.Version {
		return MatchReview{}, ErrStale
	}
	var csv, plan Fact
	for _, f := range s.Facts {
		if f.ID == in.CSV {
			csv = f
		}
		if f.ID == in.Scheduled {
			plan = f
		}
	}
	if !debitMatch(csv, plan) && !incomeMatch(csv, plan) {
		return MatchReview{}, ErrCandidate
	}
	key := pairKey(csv, plan)
	prev, known := s.decisions[key]
	same := in.Choice == "same"
	if !known || (!same && in.Choice != "distinct") || prev == same {
		return MatchReview{}, ErrCandidate
	}
	if same && (s.linked[plan.ID] != "" || s.paymentInUse(csv.ID)) {
		return MatchReview{}, ErrCandidate
	}
	before, e := s.Compare(nil)
	if e != nil {
		return MatchReview{}, e
	}
	pair := Pair{csv, plan, s.Evidence[csv.ID].Source, true}
	r := MatchReview{Version: s.Version, Original: s.savedMatch(pair, prev), Before: before.Current}
	// 通常の取り込みからは保存済みの判断を上書きできない。この組だけ再判定する。
	s.decisions[key] = same
	pending, e := s.reconcile(nil)
	if now, ok := s.decisions[key]; e != nil || len(pending) > 0 || !ok || now != same || (s.linked[plan.ID] == csv.ID) != same {
		return MatchReview{}, ErrCandidate
	}
	after, e := s.Compare(nil)
	if e != nil {
		return MatchReview{}, ErrCandidate
	}
	r.Updated = s.savedMatch(pair, same)
	r.After = after.Current
	r.ID, e = b.stage(s, 1)
	return r, e
}
func (s Snapshot) paymentInUse(id string) bool {
	for _, v := range s.linked {
		if v == id {
			return true
		}
	}
	return false
}
