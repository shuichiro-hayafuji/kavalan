package consult

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"
)

// Evidence は取り込み根拠。相談AIの照会結果には含めない。
type Evidence struct {
	Source   string
	Included bool
}
type Balance struct {
	AsOf   string
	Yen    *int64
	Source string
}
type Candidate struct {
	// 基準日当日の銀行明細について本人が選んだ反映状況。
	BasisChoice string `json:",omitempty"`
	Fact        Fact
	Evidence    Evidence
	Select      bool
	// 重複候補とは別取引であることを本人が確認した場合に限る。
	IncomeToken string `json:",omitempty"`
	Distinct    bool
}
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
type RowReview struct {
	PendingKey      string                 `json:",omitempty"`
	RemovalImpact   *int64                 `json:",omitempty"`
	RemovalReason   string                 `json:",omitempty"`
	NewlyCounted    *int64                 `json:",omitempty"`
	RecurringIncome []RecurringIncomeMatch `json:",omitempty"`
	AmountDelta     *int64                 `json:",omitempty"`
	Status          string
	Before          *Fact
	BeforeEvidence  Evidence
	Candidate       Candidate
	Matches         []string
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
type ConfirmImport struct{ ID, Version, OperationID string }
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

var ErrCandidate = errors.New("取込候補を確認してください")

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
func samePayment(a, b Fact) bool {
	return a.Date != "" && a.Date == b.Date && a.Yen != nil && b.Yen != nil && *a.Yen == *b.Yen
}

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
	index := map[string]int{}
	for i, f := range s.Facts {
		index[f.ID] = i
	}
	seen := map[string]bool{}
	touched := map[string]bool{}
	blocked := false
	incomeCount := 0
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
	for _, row := range in.Rows {
		f := row.Fact
		if managedID(f.ID) || strings.TrimSpace(f.ID) == "" || seen[f.ID] || strings.TrimSpace(f.Category) == "" {
			return Review{}, Snapshot{}, 0, ErrCandidate
		}
		seen[f.ID] = true
		bankAtBasis := out.AsOf != "" && strings.HasPrefix(f.ID, "csv/") && strings.HasPrefix(row.Evidence.Source, "bank/") && f.Confidence == "confirmed" && f.Date == out.since()
		if row.BasisChoice != "" {
			if !bankAtBasis || (row.BasisChoice != "included" && row.BasisChoice != "pending") {
				return Review{}, Snapshot{}, 0, ErrCandidate
			}
			row.Evidence.Included = row.BasisChoice == "included"
		}
		r := RowReview{Candidate: row, Status: "new"}
		i, exists := index[f.ID]
		if exists {
			prior := s.Facts[i]
			r.Before = &prior
			// 同じ入出金方向の差額。支出が減ると正の値になる。
			if f.Yen != nil && prior.Yen != nil && (*f.Yen < 0) == (*prior.Yen < 0) {
				delta := *f.Yen - *prior.Yen
				r.AmountDelta = &delta
			}
			r.BeforeEvidence = s.Evidence[f.ID]
			// 同じ基準日の再取込では、直近の残高照合をファイルの古い判定で上書きしない。
			unchanged := reflect.DeepEqual(prior, f) && row.Evidence.Source == r.BeforeEvidence.Source
			if strings.HasPrefix(f.ID, "csv/") && prior.Date == f.Date && prior.Confidence == "confirmed" && f.Confidence == "confirmed" &&
				((s.ForecastStart != "" && prior.Date == s.since() && !bankAtBasis) ||
					(s.AsOf != "" && f.Date <= s.since() && unchanged)) {
				row.Evidence.Included = r.BeforeEvidence.Included
				r.Candidate = row
			}
			r.Status = "updated"
			if reflect.DeepEqual(prior, f) && row.Evidence == r.BeforeEvidence {
				r.Status = "registered"
			}
		}
		if r.Status != "registered" {
			if row.Select && bankAtBasis && row.BasisChoice == "" {
				return Review{}, Snapshot{}, 0, ErrCandidate
			}
			for _, other := range out.Facts {
				recurring := sameIncomeDay(f, other)
				if f.ID == other.ID || (!recurring && !samePayment(other, f)) {
					continue
				}
				// 照合画面で一組ずつ判断する取引には、一括の別取引確認を求めない。
				if s.linked[f.ID] == other.ID || s.linked[other.ID] == f.ID ||
					debitMatch(f, other) || debitMatch(other, f) ||
					incomeMatch(f, other) || incomeMatch(other, f) {
					continue
				}
				if recurring {
					incomeCount++
					if incomeCount > 1000 {
						return Review{}, Snapshot{}, 0, ErrLimit
					}
					r.RecurringIncome = append(r.RecurringIncome, RecurringIncomeMatch{Yen: *other.Yen, Delta: *f.Yen - *other.Yen, Included: s.Evidence[other.ID].Included, Linked: s.linked[other.ID] != ""})
				}
				r.Matches = append(r.Matches, other.ID)
			}
			if err := r.checkIncomeChoice(s.Version); err != nil {
				return Review{}, Snapshot{}, 0, err
			}
			if len(r.Matches) > 0 && !r.Candidate.Distinct || strings.TrimSpace(row.Evidence.Source) == "" || f.Confidence != "unknown" && (f.Yen == nil || f.Date == "") {
				r.Status = "review"
			}
		}
		rev.Rows = append(rev.Rows, r)
		if !row.Select || r.Status == "registered" {
			continue
		}
		if r.Status == "review" {
			blocked = true
			continue
		}
		if exists {
			out.Facts[i] = f
		} else {
			out.Facts = append(out.Facts, f)
		}
		if out.Evidence == nil {
			out.Evidence = map[string]Evidence{}
		}
		out.Evidence[f.ID] = row.Evidence
		touched[f.ID] = true
		count++
	}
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
		if l.PhotoID != "" && b.daily.originals[l.PhotoID] == nil {
			return Review{}, ErrCandidate
		}
		if in.Purchase != nil && (l.PurchaseID != in.Purchase.Purchase.ID || in.Purchase.Remove) {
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
	if len(b.pending) >= 32 {
		return "", ErrLimit
	}
	id, err := identifier()
	if err != nil {
		return "", err
	}
	if b.pending == nil {
		b.pending = map[string]pendingImport{}
	}
	b.pending[id] = pendingImport{receipt, clone(out), count}
	return id, nil
}

func (b *Book) Discard(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, id)
}

func (b *Book) Import(c ConfirmImport) (Imported, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.importLocked(c)
}

func (b *Book) importLocked(c ConfirmImport) (Imported, error) {
	if c.ID == "" || c.OperationID == "" || len(c.OperationID) > 128 {
		return Imported{}, ErrCandidate
	}
	if _, ok := b.completed[c.OperationID]; ok {
		return Imported{}, ErrConflict
	}
	if prior, ok := b.imports[c.OperationID]; ok {
		if c != prior.request {
			return Imported{}, ErrConflict
		}
		var r Imported
		err := json.Unmarshal(prior.data, &r)
		return r, err
	}
	if c.Version != b.state.Version {
		return Imported{}, ErrStale
	}
	p, ok := b.pending[c.ID]
	if !ok {
		return Imported{}, ErrCandidate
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
	if err = b.journal.save(entry{Statement: p.statement, State: p.state, Import: &c, Response: data}); err != nil {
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
