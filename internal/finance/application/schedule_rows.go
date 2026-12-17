package application

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// ScheduleRows は請求に含まれる額を差し引き、包含が不明な予定は保留する。
func ScheduleRows(from, to time.Time, rules []domain.Series, bills []domain.Bill) ([]Candidate, []domain.BillAllocation, error) {
	lines, err := domain.AllocateBills(from, to, rules, bills)
	if err != nil {
		return nil, nil, err
	}
	var rows []Candidate
	for _, b := range bills {
		value := -b.Amount
		confidence := "estimated"
		if b.Confirmed {
			confidence = "confirmed"
		}
		rows = append(rows, Candidate{Fact: Fact{ID: b.Key(), Category: b.Card + " 請求", Date: b.Payment, Yen: &value, Confidence: confidence}, Evidence: Evidence{Source: "カード別請求"}})
	}
	for _, line := range lines {
		if line.Remaining == 0 {
			continue
		}
		value := line.Remaining
		confidence := "estimated"
		source := "利用日 " + line.Use
		if line.Card != "" {
			source += " ・ " + line.Card
		}
		if line.Review {
			confidence = "unknown"
			source += " ・ 請求への包含を要確認"
		}
		rows = append(rows, Candidate{Fact: Fact{ID: "series/" + line.Key, Category: line.Category, Date: line.Payment, Yen: &value, Confidence: confidence}, Evidence: Evidence{Source: source}})
	}
	return rows, lines, nil
}
