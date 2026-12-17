package consult

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"sync"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// Book は本人一人分の家計。NewBook はメモリのみ、OpenLocalBook は復元用の記録を持つ。
type Book struct {
	sessions        SessionStore
	previous        *previousBook
	statementOrder  []string
	statementDrafts map[string]statementDraft
	lastStatements  map[string]StatementReceipt
	daily           dayLog
	journal         *journal
	records         *recordLog
	imports         map[string]importReceipt
	pending         application.Pending[pendingImport]
	photoMu         sync.Mutex
	mu              sync.Mutex
	state           Snapshot
	threads         map[string]*Thread
	completed       map[string]receipt
}

type Choice application.Choice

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
	b.threads[id] = &Thread{id: id, sessions: b.sessions}
	return id, nil
}

func (b *Book) thread(id string) (*Thread, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.threads[id]
	if t == nil {
		return b.restoreThread(id)
	}
	return t, nil
}

var ErrConflict = application.ErrConflict

// Adopt はアプリから受けた番号でサーバー内の差分を取得する。
// 金額の再入力は受け付けず、再計算が成功してから家計の版を進める。
func (b *Book) Adopt(c Choice) (Adoption, error) {
	return b.adopt(application.Owner, c)
}

func (b *Book) adopt(actor application.Authority, c Choice) (Adoption, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, occupied := b.imports[c.OperationID]
	done, exists := b.completed[c.OperationID]
	var prior *application.Choice
	if exists {
		prior = (*application.Choice)(&done.choice)
	}
	cmd := application.Choice(c)
	replay, err := cmd.Authorize(actor, b.state.Version, occupied, prior)
	if err != nil {
		return Adoption{}, err
	}
	if replay {
		var a Adoption
		if err := json.Unmarshal(done.data, &a); err != nil {
			return Adoption{}, err
		}
		// 旧形式の記録も、保存時の日別残高から補填額と期限を復元する。
		a.Coverage = coverage(a.Current)
		return a, nil
	}
	t := b.threads[c.ThreadID]
	if t == nil {
		return Adoption{}, ErrUnauthorized
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := cmd.CheckAnswer(t.version, t.revision, !t.expired() && !t.retired && len(t.previous) > 0); err != nil {
		return Adoption{}, err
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
	updated, err := clone(b.state).prepareProposal(diffs)
	if err != nil {
		return Adoption{}, err
	}
	budgets := updated.projectionBudgets()
	revisions := make([]domain.BudgetRevision, len(diffs))
	for i, d := range diffs {
		revisions[i] = domain.BudgetRevision{ID: d.ID, Before: d.Before, After: d.After}
	}
	if !domain.ApplyRevisions(budgets, revisions) {
		return Adoption{}, ErrStale
	}
	for i, b := range budgets {
		updated.Budgets[i].Limit = b.Limit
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
		a.WithoutIncome = report.Current.WithoutIncome
	}
	data, err := json.Marshal(a)
	if err != nil {
		return Adoption{}, err
	}
	if err = b.saveRecord(entry{State: updated, Choice: &c, Response: data}); err != nil {
		return Adoption{}, err
	}
	b.completed[c.OperationID] = receipt{c, data}
	b.pending = nil
	b.retireThreads(updated, t)
	b.state = updated
	return a, nil
}
