package consult

import (
	"context"
	"encoding/json"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
	finance "github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// SessionStore は家計の確定記録と期間限定の会話を別々に管理する。
type SessionStore interface {
	AppendAdoption(context.Context, int, finance.Choice, []byte) (bool, error)
	SessionCurrent(context.Context, string, string, uint64) (bool, error)
	LoadSession(context.Context, string, string) (uint64, time.Time, []byte, error)
	SaveSession(context.Context, string, string, uint64, []byte) (time.Time, error)
}

// 確認中の入力だけを保存し、採用できる差分は再計算する。
type budgetQuestion struct {
	Rows     []NewBudgetRow
	Amount   int64
	KeepFood bool
	Funding  *budgetFunding `json:",omitempty"`
}

type budgetFunding struct {
	Delays                 []IncomeDelay `json:",omitempty"`
	ExcludeEstimatedIncome bool
	AvailableFrom          string
}

func (q *budgetQuestion) funding() *fundingSelection {
	if q == nil || q.Funding == nil {
		return nil
	}
	return &fundingSelection{delays: q.Funding.Delays, exclude: q.Funding.ExcludeEstimatedIncome, available: q.Funding.AvailableFrom, keepFood: q.KeepFood}
}

func pendingBudget(wait *newClarification, funding *fundingSelection) *budgetQuestion {
	if wait == nil || wait.amount == nil {
		return nil
	}
	q := &budgetQuestion{Amount: *wait.amount, KeepFood: wait.keepFood}
	if f := funding; f != nil {
		// 一部の条件だけで試算し直すと不足額が変わるため、復元できない組み合わせは保存しない。
		if len(f.stopOmit) != 0 || f.roomBasis != "" || len(f.moves) != 0 ||
			f.trial != nil || f.held || f.distinct || f.choiceKind != "" || f.choiceValue != "" ||
			f.waitingDate || f.shift != nil {
			return nil
		}
		q.Funding = &budgetFunding{Delays: append([]IncomeDelay(nil), f.delays...), ExcludeEstimatedIncome: f.exclude, AvailableFrom: f.available}
	}
	for _, row := range wait.rows {
		if row.New == nil {
			return nil
		}
		q.Rows = append(q.Rows, *row.New)
	}
	return q
}

func (q *budgetQuestion) restore(s Snapshot) (*newClarification, error) {
	if q == nil {
		return nil, nil
	}
	if f := q.Funding; f != nil && f.AvailableFrom != "" && s.availableDay(f.AvailableFrom) != f.AvailableFrom {
		return nil, ErrRecovery
	}
	if f := q.Funding; f != nil && len(f.Delays) != 0 {
		// 保存した照会条件を現在の見込み入金と照合し、変更は試算用の複製に限る。
		base, err := s.base()
		if err != nil {
			return nil, ErrRecovery
		}
		if _, err = s.previewInputs(base, FundingRequest{Delays: f.Delays, ExcludeEstimatedIncome: f.ExcludeEstimatedIncome}, false, &FundingResult{}); err != nil {
			return nil, ErrRecovery
		}
	}
	if q.Amount < 0 || q.Amount > 999999999 {
		return nil, ErrRecovery
	}
	proposal, err := s.newBudget(NewBudgetPreview{Version: s.Version, Rows: q.Rows})
	if err != nil {
		return nil, ErrRecovery
	}
	return &newClarification{rows: proposal.Result.Differences, amount: &q.Amount, keepFood: q.KeepFood}, nil
}

func (c balanceContext) deadlines() *domain.Deadlines {
	if len(c.Ends) == 0 {
		return nil
	}
	return (*domain.Deadlines)(&c)
}

type sessionState struct {
	Deadlines      *domain.Deadlines  `json:",omitempty"`
	Invoice        *invoiceQuestion   `json:",omitempty"`
	Allocation     *AllocationRequest `json:",omitempty"`
	Stop           *stopQuestionState `json:",omitempty"`
	BudgetQuestion *budgetQuestion    `json:",omitempty"`
	History        []string
	Expense        struct {
		Held            bool
		Label, Day, End string
		Amount          int64
	}
}

func (t *Thread) checkSession(ctx context.Context, version string, revision uint64) error {
	if t.sessions == nil {
		return nil
	}
	ok, err := t.sessions.SessionCurrent(ctx, t.id, version, revision)
	if err != nil {
		return err
	}
	if !ok {
		return ErrStale
	}
	return nil
}

func (t *Thread) expired() bool { return !t.expires.IsZero() && !time.Now().Before(t.expires) }

func (t *Thread) persist(ctx context.Context, version string, turn uint64, previous []string, x expenseTrial, state sessionState) error {
	if t.sessions == nil {
		return nil
	}

	// 再起動後に過去の未採用案を確定できないよう、会話の要約と試算に必要な入力だけを残す。
	for _, raw := range previous {
		var h historyItem
		if json.Unmarshal([]byte(raw), &h) != nil {
			return ErrRecovery
		}
		data, err := json.Marshal(historyItem{Question: h.Question, Answer: h.Answer, LocalHold: h.LocalHold, LocalAllocation: h.LocalAllocation})
		if err != nil {
			return err
		}
		state.History = append(state.History, string(data))
	}
	state.Expense.Held = x.held
	state.Expense.Label, state.Expense.Day, state.Expense.End, state.Expense.Amount = x.label, x.day, x.end, x.amount
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	expiry, err := t.sessions.SaveSession(ctx, t.id, version, turn, data)
	if err != nil {
		return err
	}
	if expiry.IsZero() {
		return ErrStale
	}
	t.expires = expiry
	return nil
}

// b.mu を保持して呼び出す。相談の所有者は家計を開いた時点で決まる。
func (b *Book) restoreThread(id string) (*Thread, error) {
	if b.sessions == nil || id == "" {
		return nil, ErrUnauthorized
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	turn, expiry, data, err := b.sessions.LoadSession(ctx, id, b.state.Version)
	if err != nil {
		return nil, err
	}
	if turn == 0 || !time.Now().Before(expiry) {
		return nil, ErrUnauthorized
	}
	var state sessionState
	if json.Unmarshal(data, &state) != nil || len(state.History) == 0 || len(state.History) > 8 {
		return nil, ErrRecovery
	}
	for i, raw := range state.History {
		var h historyItem
		if json.Unmarshal([]byte(raw), &h) != nil || len(h.Alternatives) > 0 || h.Card != nil || h.Daily != nil {
			return nil, ErrRecovery
		}
		clean, err := json.Marshal(h)
		if err != nil {
			return nil, ErrRecovery
		}
		state.History[i] = string(clean)
	}
	wait, err := state.BudgetQuestion.restore(b.state)
	if err != nil {
		return nil, err
	}
	if state.Allocation != nil && state.Allocation.validate(b.state.Version) != nil {
		return nil, ErrRecovery
	}
	stop, err := state.Stop.restore(b.state, state.Allocation)
	if err != nil {
		return nil, err
	}
	invoice, err := state.Invoice.restore(b.state)
	if err != nil {
		return nil, err
	}
	var balance balanceContext
	if d := state.Deadlines; d != nil {
		if !d.Valid(b.state.since(), b.state.End) {
			return nil, ErrRecovery
		}
		balance = balanceContext(*d)
	}
	x := state.Expense
	t := &Thread{
		id: id, sessions: b.sessions, expires: expiry, version: b.state.Version, revision: turn, previous: state.History,
		balance: balance, invoice: invoice, allocation: state.Allocation, stopView: stop,
		newWait: wait, pendingFunding: state.BudgetQuestion.funding(),
		expense: expenseTrial{held: x.Held, label: x.Label, day: x.Day, end: x.End, amount: x.Amount},
	}
	b.threads[id] = t
	return t, nil
}

// 最新版で再計算した回答も、通常の相談と同じ期限と保存範囲を適用する。
func (b *Book) installFollowUp(id string, t *Thread) error {
	t.id, t.sessions = id, b.sessions
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state := sessionState{
		Deadlines: t.balance.deadlines(), Invoice: t.invoice.question(),
		BudgetQuestion: pendingBudget(t.newWait, t.pendingFunding), Stop: t.stopView.question(), Allocation: t.allocation,
	}
	if err := t.persist(ctx, t.version, t.revision, t.previous, t.expense, state); err != nil {
		return err
	}
	b.threads[id] = t
	return nil
}

// RecentSessions は一覧を取得する間に家計が変わった場合、旧版の相談を返さない。
func (b *Book) RecentSessions(ctx context.Context) ([]application.SessionCard, error) {
	directory, ok := b.sessions.(interface {
		RecentSessions(context.Context, string) ([]application.SessionCard, error)
	})
	if !ok {
		return nil, ErrUnauthorized
	}
	b.mu.Lock()
	version := b.state.Version
	b.mu.Unlock()
	cards, err := directory.RecentSessions(ctx, version)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state.Version != version {
		return nil, ErrStale
	}
	return cards, nil
}
