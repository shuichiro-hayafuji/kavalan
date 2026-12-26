package consult

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// Difference は本人の予算からアプリが算出した費目ごとの差分。
type Difference = domain.Difference

func (s Snapshot) differences(changes []Change) []Difference {
	limits := make(map[string]int64, len(changes))
	for _, c := range changes {
		limits[c.ID] = *c.Limit
	}
	diffs := []Difference{}
	for _, b := range s.Budgets {
		if n, ok := limits[b.ID]; ok && n != b.Limit {
			diffs = append(diffs, Difference{ID: b.ID, Category: b.Category, Start: b.Start, End: b.End, Before: b.Limit, After: n, Delta: n - b.Limit})
		}
	}
	return diffs
}

// Thread は認証済みの本人と一つの相談に限定した短期履歴。
// この型を利用者間で共有しない。別の家計版を扱う場合は新しい相談を開始する。
type Thread struct {
	id             string
	sessions       SessionStore
	expires        time.Time
	expense        expenseTrial
	expenseOptions []expenseTrial
	balance        balanceContext
	recheckedBasis *dailyBasis
	unit           *budgetUnit
	retired        bool
	recent         *recentReply
	increaseDays   *increaseDates
	holdWait       *holdSelection
	holdDate       *HoldPreview
	allocation     *AllocationRequest
	stopView       *stopView
	offset         *offsetReview
	coverages      []Coverage
	periods        *periodChoice
	newWait        *newClarification
	invoice        invoiceContext
	recurring      recurringContext
	spending       spendingContext
	pendingFunding *fundingSelection
	mu             sync.Mutex
	version        string
	revision       uint64
	previous       []string
	lastRoom       string
	pair           pairContext
}

type historyItem struct {
	LocalHold        bool             `json:",omitempty"`
	LocalAllocation  bool             `json:",omitempty"`
	Card             *cardHistory     `json:",omitempty"`
	Daily            *DailyConversion `json:",omitempty"`
	Question, Answer string
	Alternatives     [][]Difference
}

func (t *Thread) Discuss(ctx context.Context, s Snapshot, revision uint64, question string, next Next) (Reply, error) {
	return t.answer(ctx, s, revision, question, agent{model: next})
}
func (t *Thread) answer(ctx context.Context, s Snapshot, revision uint64, question string, a agent) (Reply, error) {
	t.mu.Lock()
	if !t.current(s.Version, revision) {
		t.mu.Unlock()
		return Reply{}, ErrStale
	}
	question, changed := splitTopic(question)
	prior := t
	if changed {
		// 応答が確定するまで元の相談は変更しない。版と連番は同じスレッドで照合する。
		prior = &Thread{}
	}
	unit := prior.unit
	increaseDays := prior.increaseDays
	holdWait := prior.holdWait
	holdDate := prior.holdDate
	allocation := prior.allocation
	stop := prior.stopView
	offset := prior.offset
	balance := prior.balance
	expense := prior.expense
	var nextExpense expenseTrial
	localBalance := false
	invoice := prior.invoice
	localInvoice := false
	recurring := prior.recurring
	spending := prior.spending
	lastRoom := prior.lastRoom
	pair := prior.pair
	pending := prior.pendingFunding
	clarify := prior.newWait
	periods := prior.periods
	previous := append([]string(nil), prior.previous...)
	t.mu.Unlock()
	if err := t.checkSession(ctx, s.Version, revision); err != nil {
		return Reply{}, err
	}
	var reply Reply
	var follow pairContext
	var err error
	preview := func(mode string) (Reply, error) { return s.previewSelectedRoom(lastRoom, mode, clarify, pending) }
	var nextOffset *offsetReview
	var nextUnit *budgetUnit
	switch raw := strings.TrimRight(strings.TrimSpace(question), "？?。"); raw {
	case adjustOffset, restoreOffset:
		reply, nextOffset, err = s.reviewOffset(offset, raw == adjustOffset)
	case "この上限で試算して", "その上限で試算して", "この上限で予算を比較":
		reply, err = preview("")
	case "見込み入金を含む上限で試算して":
		reply, err = preview("include")
	case "見込み入金を除いた上限で試算して":
		reply, err = preview("exclude")
	default:
		if trial, x, ok, e := s.askExpense(raw, expense, balance); ok {
			reply, nextExpense, err = trial, x, e
		} else if detail, ok := balance.follow(s, raw); ok {
			reply, localBalance = detail, true
		} else if due, ok, e := s.increaseFunding(increaseDays, raw); ok {
			reply, err = due, e
		} else if inc, ok, e := s.increaseQuestion(raw, recurring); ok {
			reply, err = inc, e
		} else if h, ok, e := s.holdQuestion(raw, holdDate); ok {
			reply, err = h, e
		} else if amount, ok, e := s.followHoldAmount(raw, previous, holdWait, pending); ok {
			reply, err = amount, e
		} else if alloc, ok, e := s.followAllocation(allocation, stop, raw); ok {
			reply, err = alloc, e
		} else if room, ok, e := s.followStopRoom(stop, raw); ok {
			reply, err = room, e
		} else if compared, ok := stop.follow(raw, recurring); ok {
			reply = compared
			reply.Version = s.Version
			if stop.room.Category != "" {
				reply, err = s.stopRoom(reply.stopView, stop.room)
			}
		} else if stopped, ok, e := s.namedStop(question); ok {
			reply, err = stopped, e
		} else if chosen, ok, e := s.applyPeriods(periods, question); ok {
			reply, err = chosen, e
		} else if room, ok, e := s.askDraftRoom(question, previous, clarify, pending); ok {
			reply, err = room, e
		} else if compared, ok, e := invoice.follow(s, raw); ok {
			reply, err = compared, e
			localInvoice = true
		} else if filtered, ok, e := recurring.follow(s, question); ok {
			reply, err = filtered, e
		} else if filtered, ok, e := spending.follow(s, question); ok {
			reply, err = filtered, e
		} else if funding, ok, e := s.previewFunding(question, previous, pending); ok {
			reply, err = funding, e
			if len(reply.Proposals) == 1 {
				follow = pair
			}
		} else if revised, u, e := s.reviseUnit(unit, raw); u != nil || e != nil {
			reply, nextUnit, err = revised, u, e
		} else if revised, ok, e := s.namedRevision(question, previous, clarify, pending); ok {
			reply, err = revised, e
		} else if created, ok, e := s.reviseNew(question, previous, pending); ok {
			reply, err = created, e
		} else if p, ok := pair.parse(question); ok {
			reply, follow, err = s.pairPreview(p)
		} else {
			reply, err = s.discuss(ctx, question, a, previous, pending, clarify, stop, expense)
			nextExpense = reply.expense
			if err == nil && len(reply.BudgetPairs) == 1 && len(reply.Rooms)+len(reply.Proposals)+len(reply.Funding)+len(reply.Advice) == 0 {
				result := reply.BudgetPairs[0]
				if result.Current != nil && result.Next != nil {
					follow = pairContext{category: result.Category}
					reply.PairPrompt = "month"
				}
			}
		}
	}
	if err != nil {
		return Reply{}, err
	}
	if !localBalance {
		for _, src := range reply.Sources {
			if len(reply.balance.Ends) > 0 && src.FactQuery != nil && src.FactQuery.Kind == "room_unknown" {
				reply.DraftChoices = []string{"未確認の内訳は？"}
				break
			}
		}
	}
	s.checkChatBudgets(&reply)
	reply.spendingChoices(s)
	reply.invoiceChoices(s)
	reply.recurringChoices(s)
	reply.stopIncomeChoice(s)
	reply.serviceEndChoices(s)
	reply.trialIncomeChoice(s)
	reply.draftChoices(s)
	if nextOffset != nil {
		label := adjustOffset
		if nextOffset.adjusted {
			label = restoreOffset
		}
		reply.DraftChoices = append([]string{label}, reply.DraftChoices...)
	}
	item := historyItem{Question: question, Answer: reply.Text, Card: reply.cardHistory()}
	if reply.grounded {
		item.Answer = "照会の有無と結果をアプリ内で表示"
	}
	if reply.policyRead {
		// 日付だけの追加質問に必要な質問文を保ち、前回の方針を次の推論に渡さない。
		item.Answer = "支出方針をアプリ内で確認"
	}
	if reply.weekRead {
		item = historyItem{Question: "週次記録の照会", Answer: "アプリ内で確認"}
	} else if reply.dayRead || len(application.DaySkills(question)) > 0 {
		item = historyItem{Question: application.DailyTitle, Answer: "アプリ内で確認"}
	}
	// 端末内の候補から選んだサービス名は、次のモデル呼び出しの履歴に含めない。
	if reply.LocalPreview && (len(reply.recurring.spans) > 0 || reply.groupStop || reply.stopView != nil) {
		item.Question = "継続支出の追加照会"
		item.Answer = "対象の確認待ち"
		if reply.stopView != nil && reply.stopView.room.Category != "" {
			item.Answer = "解約後の生活費をアプリ内で確認"
		} else if reply.groupStop && reply.stopCompared {
			item.Answer = "複数の継続支出の終了をアプリ内で照会"
		} else if len(reply.Sources) > 0 && len(reply.recurring.spans) > 0 {
			span := reply.recurring.spans[0]
			item.Answer = sourcePeriod(span.Start, span.End) + "の継続支出をアプリ内で確認"
			if span.Category != "" {
				item.Answer += "（指定費目のみ）"
			}
		}
	}
	if nextExpense.label != "" {
		item.Question = "一度だけの支出"
		item.Answer = "アプリ内で確認"
	} else if localBalance {
		item.Question = "未確認の入出金の内訳"
		item.Answer = "アプリ内で確認"
	} else if len(reply.Funding) > 0 && reply.Funding[0].Through != "" && reply.Funding[0].IncludeAwaitingExpenses {
		var ends []string
		for _, f := range reply.Funding {
			ends = append(ends, f.Through)
		}
		item.Answer = "確認待ちの支出を含めた必要手取りをアプリ内で表示。照会期限は" + strings.Join(ends, "、")
	}
	if reply.invoiceRead {
		item.Answer = "カード請求をアプリ内で確認"
	}
	if localInvoice {
		item.Question = "請求の追加照会"
		item.Answer = "アプリ内で確認"
	}
	if reply.increaseLocal {
		item.Question = "継続支出の増額"
		item.Answer = "アプリ内で確認"
	}
	if reply.holdLocal {
		item.LocalHold = true
	}
	if reply.allocation != nil {
		item.LocalAllocation = true
		item.Question = "生活費の配分"
		item.Answer = "アプリ内で確認"
	}
	if len(reply.Proposals) == 1 {
		item.Daily = reply.Proposals[0].Result.Daily
	}
	for _, proposal := range reply.Proposals {
		item.Alternatives = append(item.Alternatives, proposal.Result.Differences)
		for _, d := range proposal.Result.Differences {
			if d.Hold != nil {
				item.LocalHold = true
			}
		}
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
	if !t.current(s.Version, revision) {
		return Reply{}, ErrStale
	}
	history := application.Remember(t.previous, string(b), changed)
	state := sessionState{
		Deadlines: reply.balance.deadlines(), Invoice: reply.invoice.question(),
		BudgetQuestion: pendingBudget(reply.newWait, reply.pendingFunding), Stop: reply.stopView.question(), Allocation: reply.allocation,
	}
	if err := t.persist(ctx, s.Version, t.revision+1, history, nextExpense, state); err != nil {
		return Reply{}, err
	}
	t.previous = history
	t.coverages = nil
	for _, p := range reply.Proposals {
		t.coverages = append(t.coverages, p.Result.Impact.Proposed)
	}
	if nextUnit == nil && follow.category == "" {
		nextUnit = s.unitOf(reply)
	}
	t.unit = nextUnit
	t.increaseDays = reply.increaseDays
	t.holdWait = reply.holdWait
	t.holdDate = reply.holdDate
	t.offset = nextOffset
	t.recheckedBasis = nil
	if nextOffset != nil {
		t.recheckedBasis = &nextOffset.basis
	}
	t.lastRoom = ""
	t.allocation = reply.allocation
	t.stopView = reply.stopView
	t.balance = reply.balance
	t.expense = nextExpense
	t.expenseOptions = nextExpense.options(reply.ExpensePlans)
	t.invoice = reply.invoice
	t.recurring = reply.recurring
	t.spending = reply.spending
	t.pair = follow
	t.newWait = reply.newWait
	t.periods = reply.periods
	t.pendingFunding = reply.pendingFunding
	if len(reply.Rooms) == 1 && len(reply.Proposals) == 0 && reply.Rooms[0].Feasible {
		t.lastRoom = reply.roomID
	}
	t.version = s.Version
	t.forgetReply()
	t.revision++
	reply.Revision = t.revision
	return reply, nil
}
