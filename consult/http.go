package consult

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// Load は認証済みの接続から本人を特定する。本文から本人IDを取得しない。
type Load func(*http.Request) (Snapshot, error)

var ErrUnauthorized = application.ErrUnauthorized

type Query struct {
	Kind, Start, End, Category string
}
type BudgetRef struct{ ID, Category string }

// FactLink は今回の照会に含まれるIDだけを返す。範囲外の側は空にする。
type FactLink struct{ Scheduled, CSV string }
type Selection struct {
	LedgerTotals        []LedgerTotals      `json:",omitempty"`
	BalanceDates        *BalanceDates       `json:",omitempty"`
	InvoiceComparisons  []InvoiceComparison `json:",omitempty"`
	Increases           *IncreaseReport     `json:",omitempty"`
	Stop                *StopResult         `json:",omitempty"`
	Recurring           *RecurringChange    `json:",omitempty"`
	BudgetGaps          []BudgetGap         `json:",omitempty"`
	Slots               []BudgetSlot        `json:",omitempty"`
	Spending            []SpendingSummary   `json:",omitempty"`
	BudgetPair          *BudgetPair         `json:",omitempty"`
	PolicySpans         []PolicySpan        `json:",omitempty"`
	Invoices            []InvoiceSummary    `json:",omitempty"`
	Links               []FactLink          `json:",omitempty"`
	Refs                []BudgetRef         `json:",omitempty"`
	Version, Start, End string
	Excluded            map[string]string `json:",omitempty"`
	Facts               []Fact
	Budgets             []Budget
	PolicyScopes        map[string]string `json:",omitempty"`
	Policies            map[string]string `json:",omitempty"`
	Remaining           map[string]int64  `json:",omitempty"`
}
type Preview struct {
	Version string
	Changes []Change
}

func (s Snapshot) Select(q Query) (Selection, error) {
	if _, _, err := dates(q.Start, q.End); err != nil || q.Start < s.Start || q.End > s.End {
		return Selection{}, errors.New("照会期間が不正です")
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	match := func(category string) bool { return q.Category == "" || category == q.Category }
	switch q.Kind {
	case "recurring_increase":
		return s.increaseQuery(q)
	case "recurring_stop":
		return s.stopQuery(q)
	case "recurring_period", "recurring_change":
		return s.recurringQuery(q)
	case "spending", "spending_period", "payment_mix", "payment_mix_period", "payment_mix_pair":
		return s.spending(q)
	case "ledger_period", "ledger_pair", "ledger_range":
		return s.ledgerQuery(q)
	case "month_ends", "period_ends", "before_paydays", "period_cash":
		return s.balanceDates(q)
	case "invoice_revision", "invoice_month_change":
		return s.invoiceComparison(q)
	case "invoices":
		invoices, err := s.invoiceSummaries(q)
		if err != nil {
			return Selection{}, err
		}
		r.Invoices = invoices
	case "estimated_income":
		r.Facts = s.estimatedIncome(q.Start, q.End, q.Category)
	case "facts":
		r.Facts = []Fact{}
		r.Excluded = map[string]string{}
		for _, f := range s.Facts {
			if match(f.Category) && (f.Date == "" || (f.Date >= q.Start && f.Date <= q.End)) {
				r.Facts = append(r.Facts, f)
				switch {
				case s.linked[f.ID] != "":
					r.Excluded[f.ID] = "CSVの入出金と照合済み"
				case s.Evidence[f.ID].Included:
					r.Excluded[f.ID] = "基準残高に反映済み"
				case f.Confidence == "unknown" || f.Date == "" || f.Yen == nil:
					r.Excluded[f.ID] = "確認待ち"
				case f.Date < s.since():
					r.Excluded[f.ID] = "予測期間外"
				}
			}
		}
		// 片側だけの照会で、相手側の日付・費目・金額や識別子を開示しない。
		visible := make(map[string]bool, len(r.Facts))
		for _, f := range r.Facts {
			visible[f.ID] = true
		}
		for _, f := range s.Facts {
			id := s.linked[f.ID]
			if id == "" || !visible[f.ID] && !visible[id] {
				continue
			}
			var link FactLink
			if visible[f.ID] {
				link.Scheduled = f.ID
			}
			if visible[id] {
				link.CSV = id
			}
			r.Links = append(r.Links, link)
		}
	case "budget_slots":
		slots, e := s.slots(q)
		if e == nil {
			r.BudgetGaps = s.categoryGaps(q)
		}
		r.Slots = slots
		return r, e
	case "budget_pair":
		return s.budgetPair(q)
	case "policy_period":
		return s.policyPeriod(q)
	case "budget_refs":
		if q.Start != q.End {
			return Selection{}, errors.New("予算の検索日を一つ指定してください")
		}
		for _, b := range s.Budgets {
			if match(b.Category) && b.Start <= q.Start && b.End >= q.Start {
				r.Refs = append(r.Refs, BudgetRef{b.ID, b.Category})
			}
		}
	case "budgets", "policies":
		if q.Kind == "policies" {
			if strings.TrimSpace(q.Category) == "" || q.Start != q.End || q.Start < s.since() {
				return Selection{}, errors.New("方針は費目と対象日を一つずつ指定してください")
			}
			r.Policies = map[string]string{}
			r.PolicyScopes = map[string]string{}
			r.Remaining = map[string]int64{}
		}
		r.Budgets = []Budget{}
		for _, b := range s.Budgets {
			if match(b.Category) && b.Start <= q.End && b.End >= q.Start {
				r.Budgets = append(r.Budgets, b)
				if q.Kind == "policies" {
					r.Remaining[b.ID] = b.Limit - b.Spent
					note, scope := s.policyAt(b, q.Start)
					if scope != "" {
						r.PolicyScopes[b.ID] = scope
					}
					if note != "" {
						r.Policies[b.ID] = note
					}
				}
			}
		}
	default:
		return Selection{}, errors.New("照会種別が不正です")
	}
	return r, nil
}

// Handler は照会と試算の2操作のみを公開する。
func Handler(load Load) http.Handler {
	return WithDialogue(load, nil)
}

// WithDialogue はモデル接続を設定した場合だけ会話の経路も開く。
func WithDialogue(load Load, next Next) http.Handler {
	return WithThreads(load, next, nil)
}

// ResolveThread は認証情報と会話IDから本人の相談だけを取得する。
type ResolveThread func(*http.Request, string) (*Thread, error)

func WithThreads(load Load, next Next, resolve ResolveThread) http.Handler {
	return withAgent(load, agent{model: next}, resolve)
}
func withAgent(load Load, base agent, resolve ResolveThread) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		funding := r.URL.Path == "/v1/consult/funding"
		query := r.URL.Path == "/v1/consult/query"
		chat := base.model != nil && r.URL.Path == "/v1/consult/chat"
		retrieve := resolve != nil && r.URL.Path == "/v1/consult/reply"
		if !retrieve && !funding && !chat && !query && r.URL.Path != "/v1/consult/preview" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(405)
			return
		}
		if load == nil {
			w.WriteHeader(503)
			return
		}
		s, err := load(r)
		if errors.Is(err, ErrUnauthorized) {
			w.WriteHeader(401)
			return
		}
		if err != nil || s.Version == "" {
			w.WriteHeader(503)
			return
		}
		if m, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); m != "application/json" {
			w.WriteHeader(415)
			return
		}
		if r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		dec.DisallowUnknownFields()
		var lookup replyLookup
		var message struct {
			Question, ThreadID, RequestID string
			ExpectedVersion               *string
			Revision                      uint64
		}
		// 別の収入と確認する操作は本人用の画面だけに公開する。
		var f struct {
			FundingRequest
			DistinctTrial bool
		}
		var q Query
		var p Preview
		var input any = &p
		if retrieve {
			input = &lookup
		} else if funding {
			input = &f
		} else if chat {
			input = &message
		} else if query {
			input = &q
		}
		if dec.Decode(input) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		var result any
		if retrieve {
			if lookup.ThreadID == "" || len(lookup.ThreadID) > 128 || !validRequestID.MatchString(lookup.RequestID) || lookup.Revision == 0 || lookup.Version == "" {
				w.WriteHeader(400)
				return
			}
			if lookup.Version != s.Version {
				w.WriteHeader(409)
				return
			}
			thread, e := resolve(r, lookup.ThreadID)
			if e != nil || thread == nil {
				w.WriteHeader(404)
				return
			}
			if e := thread.checkSession(r.Context(), lookup.Version, lookup.Revision); e != nil {
				if errors.Is(e, ErrStale) {
					w.WriteHeader(http.StatusConflict)
				} else {
					w.WriteHeader(http.StatusServiceUnavailable)
				}
				return
			}
			data := thread.retrieve(lookup)
			if data == nil {
				w.WriteHeader(404)
				return
			}
			result = data
		} else if chat {
			var target *Thread
			// 表示中の版は照合にだけ使い、読み込む家計の選択には使わない。
			if message.ExpectedVersion != nil && *message.ExpectedVersion != s.Version {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if message.RequestID != "" && (message.ThreadID == "" || !validRequestID.MatchString(message.RequestID)) {
				w.WriteHeader(400)
				return
			}
			if strings.TrimSpace(message.Question) == "" || len(message.Question) > 16384 {
				w.WriteHeader(400)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
			defer cancel()
			var reply Reply
			var disclosure ChatDisclosure
			observed := base
			observed.model = disclosure.observe(base.model)
			if message.ThreadID == "" {
				if message.Revision != 0 {
					w.WriteHeader(400)
					return
				}
				reply, err = s.answer(ctx, message.Question, observed)
			} else {
				if resolve == nil || len(message.ThreadID) > 128 {
					w.WriteHeader(400)
					return
				}
				thread, e := resolve(r, message.ThreadID)
				if e != nil || thread == nil {
					w.WriteHeader(404)
					return
				}
				target = thread
				reply, err = thread.answer(ctx, s, message.Revision, message.Question, observed)
			}
			switch {
			case errors.Is(err, ErrUnauthorized):
				w.WriteHeader(401)
				return
			case errors.Is(err, ErrQuota):
				w.WriteHeader(429)
				return
			case errors.Is(err, context.Canceled):
				return
			case errors.Is(err, context.DeadlineExceeded):
				w.WriteHeader(504)
				return
			case errors.Is(err, ErrStale):
				w.WriteHeader(409)
				return
			case err != nil:
				w.WriteHeader(502)
				return
			}
			reply.Disclosure = &disclosure
			if reply.Sources == nil {
				reply.Sources = []Source{}
			}
			if target != nil && message.RequestID != "" {
				target.rememberReply(message.RequestID, reply)
			}
			result = reply
		} else if funding {
			var simulation FundingResult
			simulation, err = s.funding(f.FundingRequest, f.DistinctTrial)
			if errors.Is(err, ErrStale) {
				w.WriteHeader(409)
				return
			}
			if err != nil {
				w.WriteHeader(422)
				return
			}
			// 本人向けの応答だけに候補を加え、モデルの照会結果には含めない。
			result = struct {
				FundingResult
				TrialIncome *TrialIncome `json:",omitempty"`
				DelayIncome *TrialIncome `json:",omitempty"`
			}{FundingResult: simulation, TrialIncome: s.trialIncome(simulation, "資金繰りで試算した副業の手取り"), DelayIncome: s.delayIncome(simulation)}
		} else if query {
			result, err = s.Select(q)
			if err != nil {
				w.WriteHeader(400)
				return
			}
		} else {
			if p.Version == "" {
				w.WriteHeader(400)
				return
			}
			if p.Version != s.Version {
				w.WriteHeader(409)
				return
			}
			result, err = s.Compare(p.Changes)
			if errors.Is(err, ErrChange) {
				w.WriteHeader(422)
				return
			}
			if err != nil {
				w.WriteHeader(503)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}
