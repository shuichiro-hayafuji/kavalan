package consult

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"sync"
)

// Book は本人一人分の家計。NewBook はメモリのみ、OpenLocalBook は復元用の記録を持つ。
type Book struct {
	previous        *previousBook
	statementOrder  []string
	statementDrafts map[string]statementDraft
	lastStatements  map[string]StatementReceipt
	daily           dayLog
	journal         *journal
	imports         map[string]importReceipt
	pending         map[string]pendingImport
	mu              sync.Mutex
	state           Snapshot
	threads         map[string]*Thread
	completed       map[string]receipt
}

type Choice struct {
	ThreadID, Version, OperationID string
	Revision                       uint64
	// Number は回答中に提示した案の番号。先頭を1とする。
	Number int
}

type Adoption struct {
	Unknown          *RoomUnknown `json:",omitempty"`
	WithoutIncome    *Coverage    `json:",omitempty"`
	BudgetGaps       []BudgetGap  `json:",omitempty"`
	Coverage         Coverage
	EstimatedIncomes *int
	Payments         []BudgetPayment
	Version          string
	Differences      []Difference
	Current          Scenario
}

type receipt struct {
	choice Choice
	data   []byte
}

func clone(s Snapshot) Snapshot {
	s.Food = s.Food.clone()
	s.Policies = maps.Clone(s.Policies)
	s.DefaultPolicies = maps.Clone(s.DefaultPolicies)
	s.PolicyWindows = append([]PolicyWindow(nil), s.PolicyWindows...)
	s.decisions = maps.Clone(s.decisions)
	s.linked = maps.Clone(s.linked)
	s.Purchases = append([]Purchase(nil), s.Purchases...)
	s.Schedule = s.Schedule.clone()
	s.Evidence = maps.Clone(s.Evidence)
	s.Facts = append([]Fact(nil), s.Facts...)
	for i, f := range s.Facts {
		if f.Yen != nil {
			v := *f.Yen
			s.Facts[i].Yen = &v
		}
	}
	s.Budgets = append([]Budget(nil), s.Budgets...)
	return s
}

func NewBook(s Snapshot) (*Book, error) {
	if _, err := s.Compare(nil); err != nil {
		return nil, err
	}
	return &Book{state: clone(s), threads: map[string]*Thread{}, completed: map[string]receipt{}}, nil
}

func (b *Book) Snapshot() Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return clone(b.state)
}

func identifier() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes[:]), nil
}

func (b *Book) StartThread() (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := identifier()
	if err != nil {
		return "", err
	}
	b.threads[id] = &Thread{}
	return id, nil
}

func (b *Book) thread(id string) (*Thread, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.threads[id]
	if t == nil {
		return nil, ErrUnauthorized
	}
	return t, nil
}

var ErrConflict = errors.New("操作IDが別の内容で使われました")

// Adopt はアプリから受けた番号でサーバー内の差分を取得する。
// 金額の再入力は受け付けず、再計算が成功してから家計の版を進める。
func (b *Book) Adopt(c Choice) (Adoption, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c.OperationID == "" || len(c.OperationID) > 128 || c.ThreadID == "" || c.Version == "" || c.Revision == 0 || c.Number <= 0 {
		return Adoption{}, ErrChange
	}
	if _, ok := b.imports[c.OperationID]; ok {
		return Adoption{}, ErrConflict
	}
	if done, ok := b.completed[c.OperationID]; ok {
		if done.choice != c {
			return Adoption{}, ErrConflict
		}
		var a Adoption
		if err := json.Unmarshal(done.data, &a); err != nil {
			return Adoption{}, err
		}
		// 旧形式の記録も、保存時の日別残高から補填額と期限を復元する。
		a.Coverage = coverage(a.Current)
		return a, nil
	}
	if c.Version != b.state.Version {
		return Adoption{}, ErrStale
	}
	t := b.threads[c.ThreadID]
	if t == nil {
		return Adoption{}, ErrUnauthorized
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.revision != c.Revision || t.version != c.Version {
		return Adoption{}, ErrStale
	}
	var item historyItem
	if err := json.Unmarshal([]byte(t.previous[len(t.previous)-1]), &item); err != nil {
		return Adoption{}, err
	}
	if c.Number > len(item.Alternatives) {
		return Adoption{}, ErrChange
	}
	diffs := item.Alternatives[c.Number-1]
	if len(diffs) == 0 {
		return Adoption{}, ErrChange
	}
	updated, err := clone(b.state).prepareNew(diffs)
	if err != nil {
		return Adoption{}, err
	}
	byID := make(map[string]int, len(updated.Budgets))
	for i, budget := range updated.Budgets {
		byID[budget.ID] = i
	}
	for _, d := range diffs {
		i, ok := byID[d.ID]
		if !ok || updated.Budgets[i].Limit != d.Before || d.After < updated.Budgets[i].Spent {
			return Adoption{}, ErrStale
		}
		updated.Budgets[i].Limit = d.After
	}
	report, err := updated.Compare(nil)
	if err != nil {
		return Adoption{}, err
	}
	updated.Version, err = identifier()
	if err != nil {
		return Adoption{}, err
	}
	a := Adoption{
		Unknown:    &report.Impact.Unknown,
		BudgetGaps: updated.budgetGaps(),
		Version:    updated.Version, Differences: diffs, Current: report.Current,
		Coverage: report.Impact.Current, EstimatedIncomes: &report.Impact.EstimatedIncomes,
		Payments: updated.changedPayments(diffs),
	}
	if report.Impact.EstimatedIncomes > 0 {
		events, err := updated.base()
		if err != nil {
			return Adoption{}, err
		}
		omitEstimatedIncome(events, updated.estimatedIncome(updated.since(), updated.End, ""))
		alternative, err := updated.scenario(events, nil, nil)
		if err != nil {
			return Adoption{}, err
		}
		without := coverage(alternative)
		a.WithoutIncome = &without
	}
	data, err := json.Marshal(a)
	if err != nil {
		return Adoption{}, err
	}
	if err = b.journal.save(entry{State: updated, Choice: &c, Response: data}); err != nil {
		return Adoption{}, err
	}
	b.completed[c.OperationID] = receipt{c, data}
	b.pending = nil
	b.retireThreads(updated, t)
	b.state = updated
	return a, nil
}
