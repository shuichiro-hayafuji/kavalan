package domain

// MaxSteps は1回の質問で実行する照会・試算の合計上限。
const MaxSteps = 6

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
