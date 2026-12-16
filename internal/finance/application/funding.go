// Package application は画面と相談から共通で使う家計の処理を提供する。
package application

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// CompareFunding は現行と試算を同じ入金可能日で比較し、必要額が初めて増える日を返す。
func CompareFunding(current, proposed forecast.Report, available string) (domain.FundingPlan, domain.FundingPlan, *domain.FundingIncrease) {
	a := domain.Summarize(current, available)
	b := domain.Summarize(proposed, available)
	return a, b, domain.FirstFundingIncrease(a, b)
}
