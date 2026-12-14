package consult

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

type statementInput struct {
	Version  string
	Transfer statement.Transfer
}
type statementResult struct {
	Report  statement.Report
	Batch   *CSVReview
	Invoice *invoicePreview `json:",omitempty"`
}

func (s Snapshot) previewStatement(in statementInput) (statementResult, error) {
	if in.Version != s.Version {
		return statementResult{}, ErrStale
	}
	if !in.Transfer.Valid(time.Now()) {
		return statementResult{}, CSVProblem{1, "取得結果の期間、保存日時、内容を確認してください"}
	}
	r := in.Transfer.Report
	if r.Outcome != "saved" {
		return statementResult{Report: r}, nil
	}
	invoice, err := in.Transfer.Invoice()
	if err != nil {
		return statementResult{}, CSVProblem{1, "確定請求の取得元・支払日・集計を確認してください"}
	}
	if invoice != nil {
		if invoice.Payment < s.since() {
			return statementResult{}, CSVProblem{1, "引落日が基準日より前のため、今後の請求には追加できません"}
		}
		targets, preferred := s.Schedule.targets(InvoiceSource{invoice.Service, invoice.Card, invoice.Payment})
		return statementResult{Report: r, Invoice: &invoicePreview{Invoice: *invoice, Targets: targets, Preferred: preferred}}, nil
	}
	b, err := s.ParseCSV(CSVInput{s.Version, in.Transfer.CSV})
	if err != nil {
		return statementResult{}, err
	}
	for i, row := range b.Rows {
		c := row.Candidate
		d := c.Fact.Date
		if c.Evidence.Source != r.Source() || d != "" && (d < r.From || d > r.Through) {
			return statementResult{}, CSVProblem{b.Lines[i], "取得元または入出金日が取得条件と一致しません"}
		}
	}
	return statementResult{Report: r, Batch: &b}, nil
}
