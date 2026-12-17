package consult

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	health "github.com/shuichiro-hayafuji/kavalan/internal/health/application"
)

type Evidence = application.Evidence
type Balance struct {
	AsOf   string
	Yen    *int64
	Source string
}
type Candidate = application.Candidate
type RowReview = application.RowReview
type Intake struct {
	StatementKey string
	Food         *FoodChange
	Policy       *PolicyChange
	Purchase     *PurchaseChange
	Decisions    []Decision
	Version      string
	Balance      *Balance
	Rows         []Candidate
}
type Review struct {
	ReceiptReference             string `json:",omitempty"`
	MatchedIncome, MatchedDebits []Pair `json:",omitempty"`
	BeforePolicy, AfterPolicy    string
	BeforeLedger, AfterLedger    *Ledger
	Pairs                        []Pair
	ID, Version                  string
	BeforeBalance, AfterBalance  Balance
	Rows                         []RowReview
	Before, After                Scenario
}
type ConfirmImport application.Confirmation
type Imported struct {
	BudgetGaps []BudgetGap `json:",omitempty"`
	Version    string
	Count      int
	Current    Scenario
}
type pendingImport struct {
	statement *StatementReceipt
	state     Snapshot
	count     int
}
type importReceipt struct {
	request ConfirmImport
	data    []byte
}

var ErrCandidate = application.ErrCandidate

func (s Snapshot) validateBasis() error {
	if s.ForecastStart != "" && (s.AsOf == "" || s.ForecastStart < s.Start || s.ForecastStart > s.End) {
		return ErrCandidate
	}
	if s.AsOf != "" {
		t, e := time.Parse(time.RFC3339, s.AsOf)
		if e != nil || t.In(time.FixedZone("JST", 9*3600)).Format(time.DateOnly) != s.since() || strings.TrimSpace(s.BalanceSource) == "" {
			return ErrCandidate
		}
	}
	for _, f := range s.Facts {
		if s.Evidence[f.ID].Included && (s.AsOf == "" || f.Date == "" || f.Date > s.since() || f.Confidence != "confirmed") {
			return ErrCandidate
		}
		if f.Date != "" {
			if _, err := time.Parse(time.DateOnly, f.Date); err != nil {
				return ErrCandidate
			}
		}
	}
	return nil
}

func basis(s Snapshot) Balance { return Balance{s.AsOf, &s.Opening, s.BalanceSource} }
func (s Snapshot) inspect(in Intake) (Review, Snapshot, int, error) {
	if s.Version != in.Version {
		return Review{}, Snapshot{}, 0, ErrStale
	}
	if len(in.Rows) > 1000 || len(in.Rows) == 0 && in.Balance == nil && in.Purchase == nil && in.Policy == nil && in.Food == nil {
		return Review{}, Snapshot{}, 0, ErrCandidate
	}
	old, err := s.Compare(nil)
	if err != nil {
		return Review{}, Snapshot{}, 0, err
	}
	out := clone(s)
	rev := Review{Version: s.Version, BeforeBalance: basis(s), Before: old.Current}
	if in.Food != nil && in.Food.Link != nil {
		if err := out.linkFood(in); err != nil {
			return Review{}, Snapshot{}, 0, err
		}
		rev.AfterBalance, rev.After = rev.BeforeBalance, rev.Before
		return rev, out, 1, nil
	}
	if balance := in.Balance; balance != nil {
		if balance.Yen == nil || balance.AsOf == "" || strings.TrimSpace(balance.Source) == "" {
			return Review{}, Snapshot{}, 0, ErrCandidate
		}
		out.AsOf, out.Opening, out.BalanceSource = balance.AsOf, *balance.Yen, balance.Source
	}
	rev.AfterBalance = basis(out)
	count := 0
	if in.Policy != nil {
		prior, next, n, e := out.policy(*in.Policy)
		if e != nil {
			return Review{}, Snapshot{}, 0, e
		}
		count += n
		rev.BeforePolicy = prior
		rev.AfterPolicy = next
	}
	state := out.reconciliation()
	basisDay := ""
	if out.AsOf != "" {
		basisDay = out.since()
	}
	rows, touched, blocked, err := state.ReviewRows(in.Rows, s.incomeToken, s.projectionWindow(), s.AsOf != "", basisDay)
	if err != nil {
		return Review{}, Snapshot{}, 0, err
	}
	rev.Rows = rows
	out.Facts, out.Evidence = state.Facts, state.Evidence
	count += len(touched)
	if blocked {
		return rev, Snapshot{}, 0, nil
	}
	if in.Purchase != nil {
		n, e := out.preparePayment(*in.Purchase)
		if e != nil {
			return Review{}, Snapshot{}, 0, e
		}
		count += n
		p := in.Purchase.Purchase
		if !in.Purchase.Remove && p.PaymentID == "purchase/"+p.ID {
			touched[p.PaymentID] = true
		}
	}
	if in.Food != nil && in.Food.Reference != nil {
		ref := in.Food.Reference
		if in.Purchase == nil || in.Food.Lot == nil || in.Purchase.Remove || in.Purchase.Purchase.PaymentID != "purchase/"+in.Purchase.Purchase.ID ||
			(ref.Kind != "bank" && ref.Kind != "card_payment") || strings.TrimSpace(ref.Source) == "" || strings.TrimSpace(ref.ID) == "" || strings.ContainsRune(ref.ID+ref.Source, 0) {
			return Review{}, Snapshot{}, 0, ErrCandidate
		}
		key := sourceID(ref.Kind, strings.TrimSpace(ref.Source), strings.TrimSpace(ref.ID))
		if out.Food.Refs == nil {
			out.Food.Refs = map[string]string{}
		}
		for k, v := range out.Food.Refs {
			if v == key || k == in.Purchase.Purchase.PaymentID {
				return Review{}, Snapshot{}, 0, ErrCandidate
			}
		}
		out.Food.Refs[in.Purchase.Purchase.PaymentID] = key
	}
	rev.Pairs, err = out.reconcileRows(in.Decisions, touched)
	if err != nil {
		return Review{}, Snapshot{}, 0, err
	}
	if len(rev.Pairs) > 0 {
		return rev, Snapshot{}, 0, nil
	}
	rev.MatchedIncome, rev.MatchedDebits = out.matchedPayments(touched)
	if in.Food != nil && in.Food.Reference != nil {
		payment := in.Purchase.Purchase.PaymentID
		switch {
		case out.Food.Refs[payment] == "":
			rev.ReceiptReference = "released"
		case out.linked[payment] == out.Food.Refs[payment]:
			rev.ReceiptReference = "matched"
		default:
			rev.ReceiptReference = "pending"
		}
	}
	for i, row := range rev.Rows {
		if row.Candidate.Select {
			rev.Rows[i].Candidate.Evidence = out.Evidence[row.Candidate.Fact.ID]
		}
	}
	if in.Purchase != nil {
		n, e := out.applyPurchase(*in.Purchase)
		if e != nil {
			return Review{}, Snapshot{}, 0, e
		}
		count += n
		prev, e := s.Ledger()
		if e != nil {
			return Review{}, Snapshot{}, 0, e
		}
		updated, e := out.Ledger()
		if e != nil {
			return Review{}, Snapshot{}, 0, ErrCandidate
		}
		rev.BeforeLedger = &prev
		rev.AfterLedger = &updated
	}
	if in.Food != nil {
		n, e := out.applyFood(*in.Food)
		if e != nil {
			return Review{}, Snapshot{}, 0, e
		}
		count += n
	}
	result, err := out.Compare(nil)
	if err != nil {
		return Review{}, Snapshot{}, 0, ErrCandidate
	}
	rev.After = result.Current
	// 一件の計上有無による増減を示す。残高の更新や他の行の変更は含めない。
	for i := range rev.Rows {
		r := &rev.Rows[i]
		if !r.Candidate.Select || r.Status != "updated" || r.Before == nil {
			continue
		}
		f := r.Candidate.Fact
		id := "fact/" + f.ID
		before, after := rev.Before.Forecast.Excluded[id], rev.After.Forecast.Excluded[id]
		switch {
		case before != "" && after == "" && f.Yen != nil:
			r.NewlyCounted = f.Yen
		case before == "" && after != "" && r.Before.Yen != nil:
			impact := -*r.Before.Yen
			r.RemovalImpact = &impact
			r.RemovalReason = after
		}
	}
	return rev, out, count, nil
}

// ReviewFacts は確認候補を保存するが、現在の家計には反映しない。
func (b *Book) ReviewFacts(in Intake) (Review, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if in.Food != nil && in.Food.Lot != nil {
		l := in.Food.Lot
		var purchaseID *string
		if in.Purchase != nil {
			purchaseID = &in.Purchase.Purchase.ID
		}
		if health.CheckReferences(l.input(), b.daily.hasPhoto(l.PhotoID), purchaseID, in.Purchase != nil && in.Purchase.Remove) != nil {
			return Review{}, ErrCandidate
		}
	}
	if in.StatementKey != "" && (in.Balance != nil || in.Purchase != nil || in.Policy != nil || in.Food != nil) {
		return Review{}, ErrCandidate
	}
	receipt, err := b.validateStatement(in.StatementKey, nil, in.Rows)
	if err != nil {
		return Review{}, err
	}
	rev, out, count, err := clone(b.state).inspect(in)
	if err != nil {
		return Review{}, err
	}
	if out.Version == "" || count == 0 && reflect.DeepEqual(rev.BeforeBalance, rev.AfterBalance) {
		return rev, nil
	}
	rev.ID, err = b.stageStatement(out, count, receipt)
	return rev, err
}

func (b *Book) stage(out Snapshot, count int) (string, error) {
	return b.stageStatement(out, count, nil)
}
func (b *Book) stageStatement(out Snapshot, count int, receipt *StatementReceipt) (string, error) {
	id, err := identifier()
	if err != nil {
		return "", err
	}
	if err = b.pending.Stage(id, pendingImport{receipt, clone(out), count}); err != nil {
		return "", err
	}
	return id, nil
}

func (b *Book) Discard(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending.Discard(id)
}

// Import は本人操作を確認済みの呼び出し元専用。モデルには Book を渡さない。
func (b *Book) Import(c ConfirmImport) (Imported, error) {
	return b.confirmImport(application.Owner, c)
}

func (b *Book) confirmImport(actor application.Authority, c ConfirmImport) (Imported, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.importLocked(actor, c)
}

func (b *Book) importLocked(actor application.Authority, c ConfirmImport) (Imported, error) {
	_, occupied := b.completed[c.OperationID]
	prior, exists := b.imports[c.OperationID]
	var saved *application.Confirmation
	if exists {
		saved = (*application.Confirmation)(&prior.request)
	}
	p, replay, err := b.pending.Resolve(actor, application.Confirmation(c), b.state.Version, occupied, saved)
	if err != nil {
		return Imported{}, err
	}
	if replay {
		var r Imported
		err = json.Unmarshal(prior.data, &r)
		return r, err
	}
	if p.state.Version != c.Version {
		return Imported{}, ErrStale
	}
	version, err := identifier()
	if err != nil {
		return Imported{}, err
	}
	p.state.Version = version
	result, err := p.state.Compare(nil)
	if err != nil {
		return Imported{}, err
	}
	r := Imported{Version: version, Count: p.count, Current: result.Current, BudgetGaps: p.state.budgetGaps()}
	data, err := json.Marshal(r)
	if err != nil {
		return Imported{}, err
	}
	if p.statement != nil {
		p.statement.Confirmed = time.Now().UTC()
	}
	if err = b.saveRecord(entry{Statement: p.statement, State: p.state, Import: &c, Response: data}); err != nil {
		return Imported{}, err
	}
	if b.imports == nil {
		b.imports = map[string]importReceipt{}
	}
	b.imports[c.OperationID] = importReceipt{c, data}
	b.rememberStatement(p.statement)
	b.retireThreads(p.state, nil)
	b.state = p.state
	b.pending = nil
	return r, nil
}
