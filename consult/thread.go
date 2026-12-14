package consult

import (
	"context"
	"encoding/json"
	"sync"
)

// Difference は本人の予算からアプリが算出した費目ごとの差分。
type Difference struct {
	ID, Category, Start, End string
	Before, After, Delta     int64
}

func (s Snapshot) differences(changes []Change) []Difference {
	limits := make(map[string]int64, len(changes))
	for _, c := range changes {
		limits[c.ID] = *c.Limit
	}
	diffs := []Difference{}
	for _, b := range s.Budgets {
		if n, ok := limits[b.ID]; ok && n != b.Limit {
			diffs = append(diffs, Difference{b.ID, b.Category, b.Start, b.End, b.Limit, n, n - b.Limit})
		}
	}
	return diffs
}

// Thread は認証済みの本人と一つの相談に限定した短期履歴。
// この型を利用者間で共有しない。別の家計版を扱う場合は新しい相談を開始する。
type Thread struct {
	mu       sync.Mutex
	version  string
	revision uint64
	previous []string
}

type historyItem struct {
	Question, Answer string
	Alternatives     [][]Difference
}

func (t *Thread) Discuss(ctx context.Context, s Snapshot, revision uint64, question string, next Next) (Reply, error) {
	t.mu.Lock()
	if revision != t.revision || (t.version != "" && s.Version != t.version) {
		t.mu.Unlock()
		return Reply{}, ErrStale
	}
	previous := append([]string(nil), t.previous...)
	t.mu.Unlock()
	reply, err := s.discuss(ctx, question, next, previous)
	if err != nil {
		return Reply{}, err
	}
	item := historyItem{Question: question, Answer: reply.Text}
	for _, proposal := range reply.Proposals {
		item.Alternatives = append(item.Alternatives, proposal.Result.Differences)
	}
	b, err := json.Marshal(item)
	if err != nil || len(b) > 65536 {
		return Reply{}, ErrLimit
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	if revision != t.revision {
		return Reply{}, ErrStale
	}
	// 最初の希望を残しながら直近のやり取りを含め、最大8往復を保持する。
	if len(t.previous) == 8 {
		t.previous = append(t.previous[:1], t.previous[2:]...)
	}
	t.previous = append(t.previous, string(b))
	t.version = s.Version
	t.revision++
	reply.Revision = t.revision
	return reply, nil
}
