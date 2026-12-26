package consult

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	session "github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
	consultation "github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

var (
	ErrStep  = errors.New("応答の操作を確認できません")
	ErrLimit = application.ErrLimit
	ErrStale = application.ErrStale
	ErrQuota = errors.New("利用上限に達しました")
	ErrModel = errors.New("相談への応答を取得できません")
)

// Next はモデルとの接続部。1回ごとに次の操作をJSONで返す。
// credentials や HTTP リクエストは渡さない。
type Next func(context.Context, Turn) (string, error)

type Turn struct {
	DaySkills                     []session.Skill `json:",omitempty"`
	ExpenseAvailable              bool            `json:",omitempty"`
	StopAvailable                 bool            `json:",omitempty"`
	Previous                      []string
	Question, Version, Start, End string
	History                       []Exchange
}

type Exchange struct {
	BudgetGapCounts *GapCounts `json:",omitempty"`
	Request         string
	Result          string
}

type step struct {
	DayRead             *session.Skill
	ExpenseTrial        *expenseRequest
	BalanceExpenses     *balanceExpenseRequest
	IncreaseFunding     *increaseRequest
	HoldPreview         *HoldPreview
	Allocation          *AllocationRequest
	StopRoom            *DraftRoomRequest
	StopTogether        *StopTogether
	ProposalFunding     *ProposalFunding
	ChooseBudgetPeriods *ChooseBudgetPeriods
	DraftRoom           *DraftRoomRequest
	ReviseNewBudget     *NewBudgetRevision
	NewBudgetPreview    *NewBudgetPreview
	ReviseCard          *CardRevision
	CardPreview         *CardPreview
	DailyPreview        *DailyPreview
	PeriodPreview       *PeriodPreview
	Room                *RoomRequest
	Funding             *FundingRequest
	Shopping            *Shopping
	Query               *Query
	Preview             *Preview
	Answer              string
}

// Proposal の計算値はアプリが生成し、モデルの返答からは受け取らない。
type Proposal struct {
	Input  Preview
	Result Comparison
}

type Reply struct {
	grounded      bool
	invoiceRead   bool
	policyRead    bool
	dayRead       bool
	weekRead      bool
	ExpenseHeld   bool          `json:",omitempty"`
	ExpensePlans  []ExpensePlan `json:",omitempty"`
	expense       expenseTrial
	ReaskQuestion string `json:",omitempty"`
	balance       balanceContext
	periodUnit    *budgetUnit
	Disclosure    *ChatDisclosure `json:",omitempty"`
	increaseDays  *increaseDates
	holdWait      *holdSelection
	increaseLocal bool
	holdLocal     bool
	holdDate      *HoldPreview
	DelayIncome   *TrialIncome `json:",omitempty"`
	TrialIncome   *TrialIncome `json:",omitempty"`
	ServiceEnds   []ServiceEnd `json:",omitempty"`

	allocationChanges []Change
	Reallocated       bool `json:",omitempty"`

	allocation      *AllocationRequest
	stopView        *stopView
	groupStop       bool
	stopCompared    bool
	Rechecked       bool `json:",omitempty"`
	periods         *periodChoice
	FactWindows     []FactWindow  `json:",omitempty"`
	BudgetChecks    []BudgetCheck `json:",omitempty"`
	DraftChoices    []string      `json:",omitempty"`
	newWait         *newClarification
	invoice         invoiceContext
	recurring       recurringContext
	spending        spendingContext
	SpendingChoices []string          `json:",omitempty"`
	Spending        []SpendingSummary `json:",omitempty"`
	pendingFunding  *fundingSelection
	CardPrompt      string       `json:",omitempty"`
	PairPrompt      string       `json:",omitempty"`
	BudgetPairs     []BudgetPair `json:",omitempty"`
	roomID          string
	LocalPreview    bool           `json:",omitempty"`
	Rooms           []SpendingRoom `json:",omitempty"`
	PreviousCount   int
	Sources         []Source
	Funding         []FundingResult
	Advice          []Advice
	Revision        uint64
	Text            string
	Version         string
	Proposals       []Proposal
}

func parseStep(raw string) (step, error) {
	var op step
	if len(raw) > 32768 {
		return op, ErrStep
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&op) != nil || d.Decode(new(any)) != io.EOF {
		return step{}, ErrStep
	}
	if !session.Allowed(raw) {
		return step{}, ErrStep
	}
	return op, nil
}

// Discuss は一つの版を使い、最大6回の照会・試算と最後の返答を処理する。
func (s Snapshot) Discuss(ctx context.Context, question string, next Next) (Reply, error) {
	return s.answer(ctx, question, agent{model: next})
}
func (s Snapshot) answer(ctx context.Context, question string, a agent) (Reply, error) {
	if err := ctx.Err(); err != nil {
		return Reply{}, err
	}
	if trial, _, ok, e := s.askExpense(strings.TrimRight(strings.TrimSpace(question), "？?。"), expenseTrial{}, balanceContext{}); ok {
		return trial, e
	}
	r, local, e := s.holdQuestion(question, nil)
	if !local {
		r, local, e = s.followAllocation(nil, nil, strings.TrimRight(strings.TrimSpace(question), "？?。"))
	}
	if !local {
		r, local, e = s.namedStop(question)
	}
	if !local {
		r, e = s.discuss(ctx, question, a, nil, nil, nil, nil, expenseTrial{})
	}
	if e == nil {
		s.checkChatBudgets(&r)
		r.serviceEndChoices(s)
		r.trialIncomeChoice(s)
	}
	return r, e
}

func (s Snapshot) discuss(ctx context.Context, question string, a agent, previous []string, pending *fundingSelection, wait *newClarification, stop *stopView, prior expenseTrial) (Reply, error) {
	if a.model == nil || s.Version == "" || strings.TrimSpace(question) == "" || len(question) > 16384 {
		return Reply{}, ErrStep
	}
	turn := Turn{ExpenseAvailable: prior.valid(s), StopAvailable: stop != nil, Question: question, Version: s.Version, Start: s.since(), End: s.End}
	if a.book != nil {
		turn.DaySkills = session.DaySkills(question)
	}
	week, detail, weekly := session.WeekSkill(question)
	weekly = weekly && a.weekPlans != nil && a.book != nil
	if weekly {
		turn.DaySkills = []session.Skill{week}
	}
	reply := Reply{Version: s.Version, PreviousCount: len(previous), Sources: []Source{}}
	period := sourcePeriod(turn.Start, turn.End)
	draftRows := lastNew(previous)
	keepDraftFood := keepFoodMention.MatchString(question) || pending != nil && pending.keepFood
	if wait != nil {
		draftRows = wait.rows
		keepDraftFood = keepDraftFood || wait.keepFood
	}
	history := modelHistory(previous)
	// 日付と照会先が明示された日別確認では、前の相談内容を推論に渡さない。
	if len(turn.DaySkills) > 0 {
		turn.ExpenseAvailable, turn.StopAvailable = false, false
		history = nil
	}
	var card, revised *Reply
	var ranges []Query
	var notices, balances []string
	var bills []Source
	var provisional bool
	var policy policyEvidence
	var increases *IncreaseReport
	var due *Reply
	increaseCalls := 0
	var balance balanceContext
	balanceCalls := 0
	pendingExpenseTrials := false
	var expenseResults []expenseSummary
	var invoices invoiceContext
	invoiceCalls := 0
	var recurring recurringContext
	recurringCalls := 0
	queried := map[string]bool{}
	for {
		if err := ctx.Err(); err != nil {
			return Reply{}, err
		}
		if reply.dayRead && !a.current(s.Version) {
			return Reply{}, ErrStale
		}
		input := turn
		input.DaySkills = slices.Clone(turn.DaySkills)
		input.Previous = slices.Clone(history)
		input.History = modelExchanges(turn.History)
		var calculated string
		raw, err := a.model(context.WithValue(ctx, calculationKey{}, &calculated), input)
		if ctx.Err() != nil {
			return Reply{}, ctx.Err()
		}
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return Reply{}, context.DeadlineExceeded
			}
			if errors.Is(err, ErrUnauthorized) {
				return Reply{}, ErrUnauthorized
			}
			if errors.Is(err, ErrQuota) {
				return Reply{}, ErrQuota
			}
			return Reply{}, ErrModel
		}
		if reply.dayRead && !a.current(s.Version) {
			return Reply{}, ErrStale
		}
		action, err := parseStep(raw)
		if err != nil {
			return Reply{}, err
		}
		if weekly {
			if action.DayRead == nil || *action.DayRead != week {
				return Reply{}, ErrStep
			}
			return a.weekReply(s.Version, week, detail)
		}
		if action.Answer != "" && strings.TrimSpace(action.Answer) != "" {
			if len(turn.DaySkills) > 0 {
				reply.Text = dailyAnswer(turn.DaySkills, reply.Sources)
				return reply, nil
			}
			// 同じカードの別月や別カードの照会結果を混ぜず、未確認額も計算側の表記を使う。
			for _, bill := range bills {
				text := bill.Detail
				if len(turn.History) > 1 {
					text = bill.Scope + "\n" + text
				}
				notices = append(notices, text)
			}
			// 追加照会で確定分だけを取得しても、先に見つけた未確認分は消さない。
			if provisional || len(notices) > 0 {
				notices = append(notices, balances...)
				action.Answer = strings.Join(notices, "\n")
				if pendingExpenseTrials {
					action.Answer = "現在の予算と、期限内に見込み入金があればその金額も含めて試算しています。\n" + action.Answer
				}
				if pendingExpenseTrials && len(reply.Funding) > 1 {
					action.Answer = "期限別の試算を比較しました。以下は未確認の入出金を除いた残高です。\n" + action.Answer
				}
			} else {
				reply.policyRead = policy.checked
				if raw != calculated && !policy.paused && consultation.NeedsEvidence(action.Answer) {
					reply.grounded = true
					action.Answer = financeSummary(reply.Sources)
					if revised != nil && len(revised.Rooms) == 1 && !revised.Rooms[0].Feasible {
						action.Answer = "支出を抑えても不足が残ります。"
					}
				}
				action.Answer = policy.answer(action.Answer)
				if policy.paused && len(balances) > 0 {
					action.Answer += "\n" + strings.Join(balances, "\n")
				}
			}
			if due != nil {
				due.grounded = reply.grounded
				due.Text += "\n" + action.Answer
				return *due, nil
			}
			if revised != nil {
				revised.Sources = append(reply.Sources, revised.Sources...)
				revised.Spending = reply.Spending
				revised.grounded = reply.grounded
				revised.Text += "\n" + action.Answer
				return *revised, nil
			}
			if card != nil {
				card.Sources = append(reply.Sources, card.Sources...)
				card.Spending = reply.Spending
				card.grounded = reply.grounded
				card.Text += "\n" + action.Answer
				return *card, nil
			}
			if balanceCalls == len(turn.History) {
				reply.balance = balance
			}
			if invoiceCalls == len(turn.History) {
				reply.invoice = invoices
			}
			if recurringCalls == len(turn.History) {
				reply.recurring = recurring
			}
			if len(ranges) == len(turn.History) {
				for _, q := range ranges {
					if !slices.Contains(reply.spending.ranges, q) {
						reply.spending.ranges = append(reply.spending.ranges, q)
					}
				}
			}
			if len(turn.History) != 1 {
				reply.stopView = nil
			}
			if len(turn.History) == 1 {
				reply.offerIncreaseFunding(increases)
			}
			if len(expenseResults) > 0 {
				s.describeExpenses(&reply, reply.expense, expenseResults)
			}
			if pendingExpenseTrials || len(expenseResults) > 0 {
				reply.Text += "\n" + action.Answer
				return reply, nil
			}
			reply.Text = action.Answer
			return reply, nil
		}
		if len(turn.History) >= consultation.MaxSteps {
			return Reply{}, ErrLimit
		}
		var result any
		if len(expenseResults) > 0 && action.ExpenseTrial == nil {
			return Reply{}, ErrStep
		}
		if pendingExpenseTrials && action.BalanceExpenses == nil && (action.Query == nil || BalanceDateTitle(action.Query.Kind) == "") {
			return Reply{}, ErrStep
		}
		if due != nil && action.IncreaseFunding == nil {
			return Reply{}, ErrStep
		}
		if revised != nil && action.Query == nil {
			return Reply{}, ErrStep
		}
		if card != nil && action.Query == nil && action.CardPreview == nil && action.ReviseCard == nil {
			return Reply{}, ErrStep
		}
		if reply.dayRead && action.DayRead == nil && action.Query == nil {
			return Reply{}, ErrStep
		}
		if action.DayRead != nil {
			if err := a.addRead(&turn, &reply, *action.DayRead); err != nil {
				return Reply{}, err
			}
			continue
		}
		if action.HoldPreview != nil {
			if len(turn.History) != 0 {
				return Reply{}, ErrStep
			}
			return s.previewHold(*action.HoldPreview)
		}
		if action.Allocation != nil {
			if len(turn.History) == 1 {
				stop = reply.stopView
			}
			if len(turn.History) > 1 || len(turn.History) == 1 && stop == nil {
				return Reply{}, ErrStep
			}
			a, e := s.allocate(*action.Allocation, stop)
			a.Sources = append(reply.Sources, a.Sources...)
			return a, e
		}
		if action.StopRoom != nil {
			if len(turn.History) == 1 {
				stop = reply.stopView
			}
			if len(turn.History) > 1 || stop == nil {
				return Reply{}, ErrStep
			}
			room, e := s.stopRoom(stop, *action.StopRoom)
			room.Sources = append(reply.Sources, room.Sources...)
			return room, e
		}
		if action.ChooseBudgetPeriods != nil {
			return s.choosePeriods(*action.ChooseBudgetPeriods, queried, reply)
		}
		if action.ExpenseTrial != nil {
			if len(turn.History) != balanceCalls+len(expenseResults) || balanceCalls > 0 && len(balance.Ends) == 0 {
				return Reply{}, ErrStep
			}
			trial, e := action.ExpenseTrial.resolve(s, prior, reply.expense, balance, expenseResults)
			if e != nil {
				return Reply{}, e
			}
			if s.expenseOverlap(trial) {
				reply.holdExpense(trial)
				if len(expenseResults) > 0 {
					reply.Text += "比較は完了していません。選んだ条件でこの支出だけを試算します。"
				}
				return reply, nil
			}
			trial.held = false
			summary, e := s.compareExpense(trial)
			if e != nil {
				return Reply{}, e
			}
			expenseResults = append(expenseResults, summary)
			reply.Sources = append(reply.Sources, s.expenseSource(trial))
			reply.expense = trial
			result = summary
		} else if action.BalanceExpenses != nil {
			if balanceCalls != len(turn.History) {
				return Reply{}, ErrStep
			}
			summary, e := s.balanceExpenseStep(&reply, balance, *action.BalanceExpenses)
			if e != nil {
				return Reply{}, e
			}
			result = summary
			pendingExpenseTrials = true
			balanceCalls++
		} else if action.IncreaseFunding != nil {
			if increases == nil || increaseCalls != len(turn.History) {
				return Reply{}, ErrStep
			}
			preview, summary, e := s.increaseStep(increases, *action.IncreaseFunding)
			if e != nil {
				return Reply{}, e
			}
			preview.PreviousCount = reply.PreviousCount
			reply.Sources = append(reply.Sources, preview.Sources...)
			preview.Sources = reply.Sources
			if preview.Funding[0].HeldTrial != nil {
				return preview, nil
			}
			due = &preview
			result = summary
			increaseCalls++
		} else if action.CardPreview != nil || action.ReviseCard != nil || action.ProposalFunding != nil {
			var preview Reply
			if action.ProposalFunding != nil {
				preview, err = s.fundingStep(reply, *action.ProposalFunding, previous, pending)
			} else if action.ReviseCard != nil {
				preview, err = s.reviseCardStep(reply, previous, card, *action.ReviseCard)
			} else {
				if len(reply.Proposals) != 1 || len(reply.Funding) != 0 {
					return Reply{}, ErrStep
				}
				preview, err = s.previewCardStep(reply, *action.CardPreview, "", false)
			}
			if err != nil {
				return Reply{}, err
			}
			if len(preview.Funding) == 0 {
				preview.Sources = append(reply.Sources, preview.Sources...)
				return preview, nil
			}
			card = &preview
			result = preview.Funding[0]
		} else if action.DraftRoom != nil {
			if len(reply.Proposals)+len(reply.Rooms)+len(reply.Funding)+len(reply.Advice) != 0 {
				return Reply{}, ErrStep
			}
			var calculated Reply
			var e error
			if pending.useProposalRoom(previous, wait) {
				calculated, e = s.timedDraftRoom(*action.DraftRoom, previous, pending, keepDraftFood)
			} else {
				calculated, e = s.draftRoom(draftRows, *action.DraftRoom, pending, keepDraftFood)
			}
			if e != nil {
				return Reply{}, e
			}
			calculated.LocalPreview = false
			revised = &calculated
			result = struct {
				Text  string
				Rooms []SpendingRoom
			}{calculated.Text, calculated.Rooms}
		} else if action.ReviseNewBudget != nil {
			if len(reply.Proposals)+len(reply.Funding) != 0 || pending != nil && (pending.waitingDate || pending.shift != nil || pending.trial != nil) {
				return Reply{}, ErrStep
			}
			q := *action.ReviseNewBudget
			q.KeepFood = q.KeepFood || keepDraftFood
			rows := draftRows
			proposal, msg, e := s.editNew(rows, q)
			if e != nil {
				return Reply{}, e
			}
			calculated, _, e := s.revisionImpact(rows, proposal, msg, q.KeepFood, pending)
			if e != nil {
				return Reply{}, e
			}
			calculated.LocalPreview = false
			revised = &calculated
			result = proposal.Result
		} else if action.NewBudgetPreview != nil {
			proposal, e := s.newBudget(*action.NewBudgetPreview)
			if e != nil {
				return Reply{}, e
			}
			reply.Proposals = append(reply.Proposals, proposal)
			reply.Sources = append(reply.Sources, newBudgetSource(proposal))
			result = proposal.Result
		} else if action.PeriodPreview != nil {
			return s.periodPreview(*action.PeriodPreview, turn, reply)
		} else if action.DailyPreview != nil {
			proposal, err := s.dailyPreview(*action.DailyPreview)
			if err != nil {
				return Reply{}, err
			}
			d := proposal.Result.Daily
			reply.Proposals = append(reply.Proposals, proposal)
			detail := fmt.Sprintf("利用済み%d円に1日%d円の%d日分を加算。", d.Spent, d.Yen, d.Days)
			if o := d.Offset; o != nil {
				detail += fmt.Sprintf("%sの未使用分から、%s以降の必要手取りを減らせる%d円を調整。", o.Category, o.Payment, o.Reduction)
			}
			reply.Sources = append(reply.Sources, source("日額から予算を試算", d.Category+" ・ "+sourcePeriod(d.Start, d.End), detail+"ほかの予算と入出金は維持。"))
			result = proposal.Result
		} else if action.Room != nil {
			room, err := s.SpendingLimit(*action.Room)
			if err != nil {
				return Reply{}, err
			}
			reply.Rooms = append(reply.Rooms, room)
			reply.roomID = action.Room.BudgetID
			reply.Sources = append(reply.Sources, source("追加収入なしで使える金額", room.Category+" ・ "+sourcePeriod(room.Start, room.End), "他の予算は維持。"+room.Through+"までの日末残高を確認し、見込み入金があれば全件除いた場合も試算。"))
			result = room
		} else if action.Funding != nil {
			plan, err := s.Funding(*action.Funding)
			if err != nil {
				return Reply{}, err
			}
			reply.Funding = append(reply.Funding, plan)
			detail := fmt.Sprintf("見込み入金の変更%d件、支払いの繰り延べ%d件で必要額と入金期限を確認。", len(plan.Delays), len(plan.Moves))
			if plan.ExcludeEstimatedIncome {
				detail = fmt.Sprintf("見込み入金を全件除外（%d件）。支払いの繰り延べ%d件。確定入金と生活費の予算を含めて比較。", plan.ExcludedCount, len(plan.Moves))
			}
			if scope := plan.PendingScope; scope != nil {
				detail += fmt.Sprintf("対象は%sの%s引落分のみ。", scope.Card, scope.Month)
			}
			if plan.IncludeAwaitingExpenses {
				detail += fmt.Sprintf("日付と金額がそろった確認待ち支出とカード別払い分を合わせて%d件、計%d円を仮に計上。未確認の入金は除外。", plan.PendingCount, plan.PendingAmount)
			}
			if plan.SeparatePendingCards {
				detail += fmt.Sprintf("カード請求に含まれるか未確認の残額%d件、計%d円を各引落予定日に別払いと仮定。", plan.PendingCount, plan.PendingAmount)
			}
			if plan.TrialNet != nil {
				detail += fmt.Sprintf("%sに副業の手取り%d円が一度入ると仮定。入金前の不足は残し、当日は支払い前に着金。入金登録なし。", plan.AvailableFrom, *plan.TrialNet)
			}
			if plan.HeldTrial != nil {
				reply.Text = fmt.Sprintf("%sの副業手取り%d円は、同日同額の入金と重なる可能性があるため、最初の試算には加算していません。別の収入と確認できた場合だけ、再試算してください。", plan.AvailableFrom, *plan.HeldTrial)
				reply.Sources = append(reply.Sources, source("補填の試算", period, detail+"同日同額の入金があるため、副業手取りの追加を保留。"))
				return reply, nil
			}
			reply.Sources = append(reply.Sources, source("補填の試算", period, detail))
			result = plan
		} else if action.Shopping != nil {
			advice, err := s.Assess(*action.Shopping)
			if err != nil {
				return Reply{}, err
			}
			reply.Advice = append(reply.Advice, advice)
			src := shoppingSource(advice)
			policy.shopping(s, *action.Shopping, advice, &src)
			reply.Sources = append(reply.Sources, src)
			result = advice
		} else if action.StopTogether != nil {
			req := *action.StopTogether
			if len(req.Categories) < 2 || len(req.Categories) > maxStopNames {
				return Reply{}, ErrStep
			}
			// 同じ引用を複数のサービス名に流用しない。
			rest := question
			for _, name := range req.Categories {
				var found bool
				_, rest, found = strings.Cut(rest, name)
				if !found || strings.TrimSpace(name) != name {
					return Reply{}, ErrStep
				}
			}
			selected, e := s.stopCategories(req.Categories, req.Start, req.End)
			if e != nil {
				return Reply{}, ErrStep
			}
			if selected.Stop.Before != nil {
				reply.stopCompared = true
				reply.stopView = &stopView{names: req.Categories, result: selected.Stop}
			}
			reply.Sources = append(reply.Sources, req.source(selected))
			result = selected
		} else if action.Query != nil {
			selected, err := s.Select(*action.Query)
			if err != nil {
				return Reply{}, ErrStep
			}
			if action.Query.Kind == "budget_slots" && selected.Start == s.since() && selected.End == s.End {
				queried[action.Query.Category] = true
			}
			if selected.Stop != nil && selected.Stop.Before != nil {
				reply.stopCompared = true
				reply.stopView = &stopView{names: []string{action.Query.Category}, result: selected.Stop}
			}
			increases = selected.Increases
			if increases != nil {
				increaseCalls++
			}
			if len(selected.InvoiceComparisons) > 0 {
				invoiceCalls++
				invoices.record(s, *action.Query, selected.InvoiceComparisons)
			}
			if selected.Recurring != nil {
				recurringCalls++
				recurring.record(*action.Query, selected.Recurring)
			}
			if len(selected.Spending) > 0 {
				kind := "spending"
				if selected.Spending[0].Mix != nil {
					kind = "payment_mix"
				}
				ranges = append(ranges, Query{Kind: kind, Start: selected.Start, End: selected.End})
				reply.Spending = append(reply.Spending, selected.Spending...)
			}
			if pair := selected.BudgetPair; pair != nil {
				reply.BudgetPairs = append(reply.BudgetPairs, *pair)
			}
			src := selectionSource(*action.Query, selected)
			policy.selection(s, *action.Query, selected, &src)
			switch action.Query.Kind {
			case "invoices", "invoice_revision", "invoice_month_change":
				reply.invoiceRead = true
				bill := src
				if action.Query.Kind == "invoices" {
					bill.Detail = selected.InvoiceDetails()
				}
				if !slices.Contains(bills, bill) {
					bills = append(bills, bill)
				}
			}
			if action.Query.Kind == "facts" {
				if note := selected.factNotice(src); note != "" && !slices.Contains(notices, note) {
					notices = append(notices, note)
				}
			}
			if v := selected.BalanceDates; v != nil {
				// 追加照会でも比較対象と期限を残し、見込みを確定額として返さない。
				provisional = provisional || v.Provisional()
				detail := src.Detail
				if action.Query.Kind == "period_cash" && (strings.Contains(question, "期間別の不足") || strings.Contains(question, "期間別の資金不足")) {
					detail = v.RiskSummary()
				}
				note := src.Title + "（" + src.Scope + "）\n" + detail
				if !slices.Contains(balances, note) {
					balances = append(balances, note)
				}
				balanceCalls++
				balance.record(v.Through)
				if v.Unknown > 0 {
					src.FactQuery = s.balanceEvidence(v.Through)
				}
			}
			reply.Sources = append(reply.Sources, src)
			result = selected
		} else {
			p := *action.Preview
			if p.Version != s.Version {
				return Reply{}, ErrStale
			}
			comparison, err := s.Compare(p.Changes)
			if err != nil {
				return Reply{}, err
			}
			reply.Proposals = append(reply.Proposals, Proposal{p, comparison})
			reply.Sources = append(reply.Sources, source("予算変更の試算", period, fmt.Sprintf("予算の差分%d件と、必須支出のみ・変更前・変更後の資金繰り。", len(comparison.Differences))))
			result = comparison
		}
		data, err := modelResult(result)
		if err != nil {
			return Reply{}, ErrLimit
		}
		x := Exchange{Request: raw, Result: string(data)}
		if action.Query != nil && action.Query.Kind == "recurring_stop" {
			x.BudgetGapCounts = s.gapCounts(nil)
		}
		if action.ExpenseTrial != nil {
			x.BudgetGapCounts = &GapCounts{Current: len(s.budgetGapsThrough(reply.expense.end))}
		} else if action.BalanceExpenses != nil {
			x.BudgetGapCounts = &GapCounts{Current: len(s.budgetGapsThrough(action.BalanceExpenses.Through))}
		} else if action.IncreaseFunding != nil {
			x.BudgetGapCounts = &GapCounts{Current: len(s.budgetGapsThrough(due.Funding[0].Through))}
		} else if action.Query == nil {
			var rows []Difference
			switch {
			case action.DraftRoom != nil:
				rows = draftRows
			case action.CardPreview != nil || action.ReviseCard != nil || action.ProposalFunding != nil:
				if card != nil && len(card.Proposals) == 1 {
					rows = card.Proposals[0].Result.Differences
				}
			default:
				if c, ok := result.(Comparison); ok {
					rows = c.Differences
				}
			}
			x.BudgetGapCounts = s.gapCounts(rows)
		}
		turn.History = append(turn.History, x)
	}
}
