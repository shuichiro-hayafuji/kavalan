package consult

import (
	"encoding/json"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

// 取得内容は保存せず、同じ取得結果を開いたときだけ前回の操作を示す。
type StatementReceipt struct {
	Key       string
	Confirmed time.Time
	Selected  int
}
type statementTrace struct {
	StatementKey string            `json:",omitempty"`
	LastImport   *StatementReceipt `json:",omitempty"`
}
type statementDraft struct {
	version        string
	source         string
	rows           map[string]bool
	invoice        *InvoiceSource
	pendingPayment int
}

func (b *Book) statementReview(in statementInput) (statementResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	result, err := clone(b.state).previewStatement(in)
	if err != nil || result.Report.Outcome != "saved" {
		return result, err
	}
	data, err := json.Marshal(result.Report)
	if err != nil {
		return statementResult{}, ErrCandidate
	}
	key := statement.Digest(string(data))
	trace := statementTrace{StatementKey: key}
	if r, ok := b.lastStatements[key]; ok {
		trace.LastImport = &r
	}
	d := statementDraft{version: in.Version, source: result.Report.Source()}
	if i := result.Invoice; i != nil {
		i.statementTrace = trace
		d.invoice = &InvoiceSource{i.Service, i.Card, i.Payment}
		d.pendingPayment = i.PendingPayment
	} else {
		result.Batch.statementTrace = trace
		d.rows = map[string]bool{}
		for _, row := range result.Batch.Rows {
			if id := row.Candidate.Fact.ID; id != "" {
				d.rows[id] = true
			}
		}
	}
	if b.statementDrafts == nil {
		b.statementDrafts = map[string]statementDraft{}
	}
	if _, ok := b.statementDrafts[key]; !ok {
		if len(b.statementOrder) >= 32 {
			delete(b.statementDrafts, b.statementOrder[0])
			b.statementOrder = b.statementOrder[1:]
		}
		b.statementOrder = append(b.statementOrder, key)
	}
	b.statementDrafts[key] = d
	return result, nil
}

func (b *Book) validateStatement(key string, src *InvoiceSource, rows []Candidate) (*StatementReceipt, error) {
	if key == "" {
		return nil, nil
	}
	d, ok := b.statementDrafts[key]
	if !ok || d.version != b.state.Version {
		return nil, ErrStale
	}
	receipt := &StatementReceipt{Key: key}
	if src != nil {
		if d.invoice == nil || *src != *d.invoice {
			return nil, ErrCandidate
		}
		receipt.Selected = 1
	} else {
		if d.invoice != nil {
			return nil, ErrCandidate
		}
		seen := map[string]bool{}
		for _, row := range rows {
			if !row.Select {
				continue
			}
			id := row.Fact.ID
			if seen[id] || !d.rows[id] || row.Evidence.Source != d.source {
				return nil, ErrCandidate
			}
			seen[id] = true
		}
		receipt.Selected = len(seen)
		if receipt.Selected == 0 {
			return nil, ErrCandidate
		}
	}
	return receipt, nil
}

func (b *Book) rememberStatement(r *StatementReceipt) {
	if r == nil {
		return
	}
	if b.lastStatements == nil {
		b.lastStatements = map[string]StatementReceipt{}
	}
	b.lastStatements[r.Key] = *r
}
