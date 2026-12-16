package consult

import (
	"encoding/json"
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// 試算の型が分かる時点で要約し、接続先にかかわらず同じ範囲で渡す。
func modelResult(result any) ([]byte, error) {
	// 要約後に小さくなる場合も、元の試算に対する容量制限を適用する。
	data, err := json.Marshal(result)
	if err != nil || len(data) > 256*1024 {
		return nil, ErrLimit
	}
	if comparison, ok := result.(Comparison); ok {
		for _, report := range []*forecast.Report{&comparison.Required, &comparison.Current.Forecast, &comparison.Proposed.Forecast} {
			report.Days = application.PeriodClosings(*report)
		}
		return json.Marshal(comparison)
	}
	return data, nil
}

// モデル接続側で変更された件数を次の照会に持ち込まない。
func modelExchanges(history []Exchange) []Exchange {
	input := slices.Clone(history)
	for i, x := range input {
		if x.BudgetGapCounts == nil {
			continue
		}
		gaps := *x.BudgetGapCounts
		if gaps.Proposed != nil {
			count := *gaps.Proposed
			gaps.Proposed = &count
		}
		input[i].BudgetGapCounts = &gaps
	}
	return input
}
