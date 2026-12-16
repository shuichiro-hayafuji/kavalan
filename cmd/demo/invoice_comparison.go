package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var invoiceMonths = regexp.MustCompile(`^(?:([0-9]{4})年)?([0-9]{1,2})月(?:から(?:([0-9]{4})年)?([0-9]{1,2})月まで)?(?:引落)?の(.+?)の請求(?:額)?の(前回比|前月比)(?:は|を教えて|を確認)?[？?。]?$`)

func invoiceComparisonStep(t consult.Turn) (string, error) {
	const help = "引落月とカード名、比較の基準を指定してください。例「4月のデモの請求の前回比は？」「5月のデモの請求の前月比は？」"
	m := invoiceMonths.FindStringSubmatch(strings.TrimSpace(t.Question))
	if m == nil || (strings.Contains(t.Question, "前月比") && strings.Contains(t.Question, "前回比")) || strings.TrimSpace(m[5]) == "" {
		return operation("Answer", help)
	}
	monthly := m[6] == "前月比"
	if len(t.History) == 0 {
		first := paymentMonth(t, m[1], m[2])
		last := first
		if m[4] != "" {
			last = paymentMonth(t, m[3], m[4])
		}
		if first == "" || last == "" || first > last {
			return operation("Answer", "予測期間内の引落年月を西暦で指定してください。")
		}
		start := first + "-01"
		kind := "invoice_revision"
		if monthly {
			kind = "invoice_month_change"
			d, _ := time.Parse(time.DateOnly, start)
			start = d.AddDate(0, -1, 0).Format(time.DateOnly)
			if start[:7] < t.Start[:7] {
				return operation("Answer", "前月が予測期間外のため、前月比を確認できません。")
			}
		}
		d, _ := time.Parse("2006-01", last)
		end := d.AddDate(0, 1, -1).Format(time.DateOnly)
		return operation("Query", consult.Query{Kind: kind, Category: strings.TrimSpace(m[5]), Start: max(start, t.Start), End: min(end, t.End)})
	}
	var r consult.Selection
	if err := json.Unmarshal([]byte(t.History[0].Result), &r); err != nil {
		return "", err
	}
	return operation("Answer", r.InvoiceDescription(monthly))
}
