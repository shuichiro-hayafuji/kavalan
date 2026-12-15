package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var recurringQuestion = regexp.MustCompile(`^(?:(今月と翌月|今期と次期|先月と今月|前期と今期|今月|今期|来月|翌月|次期)|(` + calendar.String() + `)を含む期間)の(?:(.+?)の)?(?:固定費|継続支出|月額サービス|サブスク)(?:の増減(?:理由)?は?|の内訳は?|が増えたのはなぜ|が減ったのはなぜ|を比較|を比べて|はいくら|を教えて|は)?[？?。]?$`)

func recurringStep(t consult.Turn, m []string) (string, error) {
	q := consult.Query{Kind: "recurring_change", Start: t.Start, End: t.Start, Category: m[3]}
	if q.Category == "全費目" {
		q.Category = ""
	}
	if m[2] != "" {
		q.Start = consultationDate(t, m[2])
		q.End = q.Start
	}
	next := m[1] == "今月と翌月" || m[1] == "今期と次期" || m[1] == "来月" || m[1] == "翌月" || m[1] == "次期"
	if len(t.History) == 0 {
		if next {
			q.Kind = "recurring_period"
		}
		return operation("Query", q)
	}
	var result consult.Selection
	if err := json.Unmarshal([]byte(t.History[len(t.History)-1].Result), &result); err != nil {
		return "", err
	}
	if next && len(t.History) == 1 {
		if result.End >= t.End {
			return operation("Answer", "次期は見通しの対象外です。")
		}
		end, err := time.Parse(time.DateOnly, result.End)
		if err != nil {
			return "", err
		}
		q.Start = end.AddDate(0, 0, 1).Format(time.DateOnly)
		q.End = q.Start
		return operation("Query", q)
	}
	if result.Recurring == nil {
		return operation("Answer", "継続予定を確認できませんでした。")
	}
	return operation("Answer", result.Recurring.Description()+"繰り返し予定のみが対象です。利用額と決済額は合算しません。")
}

var stopRequest = regexp.MustCompile(`^(.+?)を(今月末?と来月末?|今月末?|来月末?|` + calendar.String() + `)(?:で|に)(?:やめたら|解約したら|終了したら)(?:どうなる)?[？?。]?$`)

func stopStep(t consult.Turn, m []string) (string, error) {
	raw := m[2]
	compare := strings.Contains(raw, "と")
	if compare {
		raw = "今月末"
		if len(t.History) > 0 {
			raw = "来月末"
		}
	}
	cutoff := consultationDate(t, raw)
	switch raw {
	case "今月", "今月末", "来月", "来月末":
		d, err := time.Parse(time.DateOnly, t.Start)
		if err != nil {
			return "", err
		}
		n := 1
		if raw == "来月" || raw == "来月末" {
			n++
		}
		cutoff = d.AddDate(0, 0, 1-d.Day()).AddDate(0, n, -1).Format(time.DateOnly)
	}
	if cutoff < t.Start || cutoff >= t.End {
		return operation("Answer", "見通しの最終日より前の終了日を指定してください。")
	}
	if len(t.History) == 0 || compare && len(t.History) == 1 {
		return operation("Query", consult.Query{Kind: "recurring_stop", Category: m[1], Start: cutoff, End: t.End})
	}
	var answer string
	gaps := false
	for _, x := range t.History {
		var r consult.Selection
		if err := json.Unmarshal([]byte(x.Result), &r); err != nil || r.Stop == nil {
			return operation("Answer", "終了試算を取得できませんでした。")
		}
		if answer != "" {
			answer += "\n\n"
		}
		answer += r.Stop.Description(m[1])
		gaps = gaps || x.BudgetGapCounts != nil && x.BudgetGapCounts.Current > 0
	}
	if gaps {
		answer += "\n予算が未設定の期間があるため、試算は暫定です。"
	}
	return operation("Answer", answer)
}
