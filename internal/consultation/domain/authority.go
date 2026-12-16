package domain

// Allowed は照会・試算・返答だけを許す。本人用操作と表示制御は含めない。
func Allowed(name string) bool {
	switch name {
	case "DayRead", "Query", "Answer", "Preview", "ExpenseTrial", "BalanceExpenses", "IncreaseFunding",
		"HoldPreview", "Allocation", "StopRoom", "StopTogether", "ProposalFunding", "ChooseBudgetPeriods",
		"DraftRoom", "ReviseNewBudget", "NewBudgetPreview", "ReviseCard", "CardPreview", "DailyPreview",
		"PeriodPreview", "Room", "Funding", "Shopping":
		return true
	}
	return false
}
