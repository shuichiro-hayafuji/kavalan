package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func isEvidenceQuestion(q string) bool {
	return strings.Contains(q, "照合") || strings.Contains(q, "二重計上")
}

// 模擬応答は指定した日・期間と費目だけを照会する。
var evidencePattern = regexp.MustCompile(`^` + dateToken + `(?:から` + dateToken + `まで)?の(.+?)(?:の照合結果|は二重計上|を照合|の二重計上)(?:を確認|を見せて|して|されている|は)?[？?。]?$`)

func evidenceStep(t consult.Turn) (string, error) {
	ask := func() (string, error) {
		return operation("Answer", "日付と費目を指定してください。例「4月15日から4月16日までの給与の照合結果は？」。全費目を調べる場合は「入出金」と指定できます。")
	}
	if len(t.History) == 0 {
		m := evidencePattern.FindStringSubmatch(strings.TrimSpace(t.Question))
		if m == nil {
			return ask()
		}
		start := consultationDate(t, m[1])
		end := start
		if m[2] != "" {
			end = consultationDate(t, m[2])
		}
		if start == "" || end == "" || start > end {
			return ask()
		}
		category := strings.TrimSpace(m[3])
		if category == "" || calendar.MatchString(category) || strings.Contains(category, "から") {
			return ask()
		}
		if category == "入出金" || category == "全費目" {
			category = ""
		}
		return operation("Query", consult.Query{Kind: "facts", Start: start, End: end, Category: category})
	}
	var r consult.Selection
	if e := json.Unmarshal([]byte(t.History[0].Result), &r); e != nil {
		return "", e
	}
	if len(r.Facts) == 0 {
		return operation("Answer", "指定した条件の入出金は見つかりませんでした。費目名と期間を確認してください。")
	}
	msg := fmt.Sprintf("照会した%d件のうち、残高計算に使うのは%d件です。", len(r.Facts), len(r.Facts)-len(r.Excluded))
	if len(r.Links) == 0 {
		msg += "照合済みの組はありません。未照合の重複は判断できません。"
	} else {
		msg += fmt.Sprintf("照合済みの%d組は予定を重ねて計上しません。", len(r.Links))
		for _, l := range r.Links {
			if l.CSV == "" || l.Scheduled == "" {
				msg += "照会範囲外の取引があります。"
				break
			}
		}
	}
	return operation("Answer", msg+"「照会と試算」から内訳を確認できます。")
}

var invoicePattern = regexp.MustCompile(`^` + dateToken + `(?:から` + dateToken + `まで)?の(.+?)の請求の内訳(?:を教えて|を見せて|は)?[？?。]?$`)

func invoiceStep(t consult.Turn) (string, error) {
	if len(t.History) == 0 {
		m := invoicePattern.FindStringSubmatch(strings.TrimSpace(t.Question))
		if m != nil {
			start := consultationDate(t, m[1])
			end := start
			if m[2] != "" {
				end = consultationDate(t, m[2])
			}
			card := strings.TrimSpace(m[3])
			if start != "" && start <= end && card != "" && !calendar.MatchString(card) {
				return operation("Query", consult.Query{Kind: "invoices", Start: start, End: end, Category: card})
			}
		}
		return operation("Answer", "引落日と登録したカード名を指定してください。例「4月18日のデモの請求の内訳は？」")
	}
	var r consult.Selection
	if err := json.Unmarshal([]byte(t.History[0].Result), &r); err != nil {
		return "", err
	}
	if len(r.Invoices) == 0 {
		return operation("Answer", "指定した条件で残高に反映する請求が見つかりません。カード名、引落期間、請求の登録状況を確認してください。")
	}
	var msg strings.Builder
	for _, v := range r.Invoices {
		msg.WriteString(v.Description())
		if v.Purchases > 0 {
			fmt.Fprintf(&msg, "購入実績の合計は%d円です。", v.Purchases)
		}
		for _, line := range v.Lines {
			if line.Pending > 0 {
				fmt.Fprintf(&msg, "%sは%d円が未確認です。", line.Category, line.Pending)
			} else {
				fmt.Fprintf(&msg, "%sは%d円を含みます。", line.Category, line.Included)
			}
		}
	}
	return operation("Answer", msg.String())
}
