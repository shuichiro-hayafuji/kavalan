package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/statement"

type monthlyCardInput struct {
	Version, Service, Source string
	Files                    [][]byte
}

type monthlyCardResult struct {
	statement.MonthlyCSV
	Report MonthlyResult
}

func (s Snapshot) monthlyCard(q monthlyCardInput) (monthlyCardResult, error) {
	if q.Version != s.Version {
		return monthlyCardResult{}, ErrStale
	}
	csv, e := statement.MonthlyCharges(q.Service, q.Source, q.Files, s.since())
	if problem, ok := e.(statement.MonthlyError); ok {
		return monthlyCardResult{}, CSVProblem{0, problem.Error()}
	}
	if e != nil {
		return monthlyCardResult{}, CSVProblem{0, "カードの種類・識別名と、各CSVの書式・件数・サイズを確認してください。"}
	}
	report, e := s.monthly(MonthlyInput{Version: q.Version, CSV: csv.CSV}, csv.Origins)
	if e != nil {
		return monthlyCardResult{}, e
	}
	return monthlyCardResult{csv, report}, nil
}
