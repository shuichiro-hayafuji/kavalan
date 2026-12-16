package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type ReliefWindow domain.ReliefWindow

func reliefWindows(before, after FundingPlan) []ReliefWindow {
	return reliefRows(domain.ReliefWindows(before, after))
}
func reliefRows(rows []domain.ReliefWindow) []ReliefWindow {
	var out []ReliefWindow
	for _, r := range rows {
		out = append(out, ReliefWindow(r))
	}
	return out
}
