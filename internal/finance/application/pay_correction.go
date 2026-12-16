package application

import (
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// PayCorrection は本人が選択したときだけ、1回分の訂正画面に渡す。
type PayCorrection struct {
	Key, Use, Payment string
	Before, Amount    int64
}

func (intent FactIntent) NewNetIncome() bool {
	return intent.NetIncome && !intent.Update && intent.Date != "" && intent.Yen != nil && *intent.Yen > 0
}

func (intent FactIntent) matchesEstimate(row domain.Entry) bool {
	return row.Category == intent.Category && row.Date == intent.Date && row.Confidence == "estimated" && row.Yen != nil && *row.Yen > 0 && !row.Included && !row.Linked
}

// EstimatedIncomeIDs は別の新規入金の可能性を残し、残り39枠に入る場合だけ訂正先を返す。
func (intent FactIntent) EstimatedIncomeIDs(entries []domain.Entry) ([]string, error) {
	if !intent.NewNetIncome() {
		return nil, nil
	}
	var ids []string
	for _, old := range entries {
		if !intent.matchesEstimate(old) ||
			domain.ManagedID(old.ID) || strings.HasPrefix(old.ID, "csv/") {
			continue
		}
		if len(ids) >= 39 {
			return nil, ErrCandidate
		}
		ids = append(ids, old.ID)
	}
	return ids, nil
}

// PayCorrections は対象日と入金予定日が一致する回だけを、台帳の順で返す。
func (intent FactIntent) PayCorrections(entries []domain.Entry, lines []domain.BillAllocation) ([]PayCorrection, error) {
	if !intent.NewNetIncome() {
		return nil, nil
	}
	eligible := map[string]domain.BillAllocation{}
	for _, line := range lines {
		if line.Category == intent.Category && line.Payment == intent.Date && line.Yen > 0 && line.Covered == 0 && !line.Review {
			eligible["series/"+line.Key] = line
		}
	}
	var matches []PayCorrection
	for _, f := range entries {
		line, ok := eligible[f.ID]
		if !ok || !intent.matchesEstimate(f) || *f.Yen != line.Yen {
			continue
		}
		if len(matches) >= 40 {
			return nil, ErrCandidate
		}
		matches = append(matches, PayCorrection{Key: line.Key, Use: line.Use, Payment: line.Payment, Before: line.Yen, Amount: *intent.Yen})
	}
	return matches, nil
}
