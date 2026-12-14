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
	Report statement.Report
	Batch  *CSVReview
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
