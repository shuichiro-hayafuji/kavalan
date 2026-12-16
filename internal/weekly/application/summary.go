package application

import (
	"fmt"
	"strings"
)

// Summary は本人向け画面の集計から、相談に必要な数値だけを取り出す。
// メモや明細、予定の件名などの自由入力は引用しない。
func (v View) Summary(detail string) (string, error) {
	lines := []string{v.Start + "〜" + v.End}
	switch detail {
	case "":
		lines = append(lines, v.planSummary(), v.budgetSummary(), v.mealSummary(), v.weightSummary())
	case "plans":
		lines = append(lines, v.planSummary())
		for _, p := range v.Plans {
			state := "実施状況は未確認"
			if p.Missed {
				state = "未実施と記録"
			}
			lines = append(lines, fmt.Sprintf("%s %02d:%02d〜%02d:%02d　%s", p.Date, p.Start/60, p.Start%60, p.End/60, p.End%60, state))
		}
	case "budget":
		lines = append(lines, v.budgetSummary())
		for i, b := range v.Budgets {
			lines = append(lines, fmt.Sprintf("予算%d（%s〜%s）　週の購入額%d円、期間の予算残%d円", i+1, b.Start, b.End, b.WeekSpent, b.Remaining))
		}
	case "meals":
		lines = append(lines, v.mealSummary())
		for _, m := range v.Meals {
			if m.Entries == 0 {
				continue
			}
			kcal := "カロリー未確認"
			if m.Known {
				kcal = fmt.Sprintf("判明分%d kcal", m.Kcal)
			}
			lines = append(lines, fmt.Sprintf("%s　%s、欠食%d件、朝昼夜の未入力%d件", m.Date, kcal, m.Skipped, len(m.Missing)))
		}
	case "weight":
		lines = append(lines, v.weightSummary())
		for _, m := range v.Measurements {
			if m.Grams > 0 {
				lines = append(lines, fmt.Sprintf("%s　%.3f kg", m.Date, float64(m.Grams)/1000))
			}
		}
	default:
		return "", ErrReview
	}
	return strings.Join(lines, "\n"), nil
}

func (v View) planSummary() string {
	if v.Planned == 0 {
		return "予定の登録はありません。"
	}
	return fmt.Sprintf("予定は%d件で、未実施の記録は%d件です。", v.Planned, v.Missed)
}
func (v View) budgetSummary() string {
	text := "家計の購入記録はありません。"
	if v.Count > 0 {
		text = fmt.Sprintf("家計の購入記録は%d件、計%d円です。", v.Count, v.Spent)
	}
	if !v.Covered {
		text += "週の一部または全部が家計の対象期間外です。"
	}
	return text
}
func (v View) mealSummary() string {
	if v.MealDays == 0 {
		return "食事の記録はありません。"
	}
	if v.KnownDays == 0 {
		return fmt.Sprintf("食事は%d日分の記録があり、カロリーは未確認です。", v.MealDays)
	}
	return fmt.Sprintf("食事は%d日分の記録があり、判明分は計%d kcalです。", v.MealDays, v.Kcal)
}
func (v View) weightSummary() string {
	if v.Weights == 0 {
		return "体重の記録はありません。"
	}
	return fmt.Sprintf("体重は%d日分の平均で%.3f kgです。", v.Weights, float64(v.Average)/1000)
}
