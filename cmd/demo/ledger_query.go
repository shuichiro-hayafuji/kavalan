package main

import (
	"encoding/json"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"regexp"
)

var ledgerQuestion = regexp.MustCompile(`^(?:(?:(今月と翌月|今期と次期|今月|今期|全期間)|` + dateToken + `から` + dateToken + `まで)の)?(?:利用日基準の)?(?:月間収支|収支)(?:は|を教えて|を比較|を比べて|を比較して)?[？?。]?$`)

func ledgerStep(t consult.Turn, m []string) (string, error) {
	q := consult.Query{Kind: "ledger_range", Start: t.Start, End: t.End}
	switch m[1] {
	case "今月と翌月", "今期と次期":
		q.Kind = "ledger_pair"
		q.End = q.Start
	case "今月", "今期":
		q.Kind = "ledger_period"
		q.End = q.Start
	}
	if m[2] != "" {
		q.Start, q.End = consultationDate(t, m[2]), consultationDate(t, m[3])
		if q.Start == "" || q.End == "" || q.Start > q.End {
			return operation("Answer", "予測期間内で開始日と終了日を指定してください。")
		}
	}
	if len(t.History) == 0 {
		return operation("Query", q)
	}
	var r consult.Selection
	if e := json.Unmarshal([]byte(t.History[0].Result), &r); e != nil {
		return "", e
	}
	return operation("Answer", r.LedgerDescription(q.Kind == "ledger_pair"))
}
