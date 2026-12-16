package consult

import (
	"fmt"
	"regexp"
	"strings"
)

var foodQuestion = regexp.MustCompile(`^(?:この案で|この案なら|この案だと)?(?:([0-9]{4}-[0-9]{2}-[0-9]{2})の)?食費(?:の日額は|の上限は|は(?:1日|一日)(?:いくら|いくらまで|いくらまで使える)|を1日いくら使える)$`)

func draftTarget(input string) (DraftRoomRequest, bool) {
	if m := foodQuestion.FindStringSubmatch(input); m != nil {
		return DraftRoomRequest{Category: "食費", Start: m[1]}, true
	}
	if m := draftQuestion.FindStringSubmatch(input); m != nil {
		return DraftRoomRequest{Category: m[2], Start: m[1]}, true
	}
	return DraftRoomRequest{}, false
}

func dailySummary(rates []DailyRate) string {
	var parts []string
	for _, v := range rates {
		period := v.Start
		if v.Start != v.End {
			period += "〜" + v.End
		}
		parts = append(parts, fmt.Sprintf("%sは1日%d円", period, v.Yen))
	}
	return strings.Join(parts, "、")
}

// 食費の照会では採用候補を作らず、同じ期間のほかの費目を見直せるようにする。
func (r *Reply) describeFood(trial Snapshot, fresh bool, rows []Difference) {
	room := r.Rooms[0]
	r.Text = "食費の予算は変更していません。"
	if room.Mode == "hold" {
		r.Text += "残額をまとめて確保するため、日額には換算していません。"
	} else if room.Mode != "daily" {
		r.Text += "指定日に一括で支払う案のため、日額には換算していません。"
	} else {
		r.Text += "案の食費を維持すると、" + dailySummary(room.BudgetDaily) + "です。"
		if room.WithoutIncome != nil {
			r.Text += "見込み入金を含む場合、"
		}
		if room.CurrentTotal > 0 {
			r.Text += fmt.Sprintf("最初の不足は%sで、%sまでに合計%d円の追加手取りが必要です。", room.CurrentDeadline, room.Through, room.CurrentTotal)
			if room.Feasible {
				r.Text += "追加の入金なしで予算内に収める場合は、" + dailySummary(room.WithinDaily) + "です。"
			}
		} else {
			r.Text += "この条件で日末の不足はありません。"
		}
	}
	if !room.Feasible {
		r.Text += fmt.Sprintf("食費の残りを使わなくても%d円不足します。", room.MinimumTotal)
	}
	if alt := room.WithoutIncome; alt != nil && room.Mode == "daily" {
		r.Text += "見込み入金をすべて除くと、"
		if !alt.Feasible {
			r.Text += fmt.Sprintf("食費の残りを使わなくても%d円不足します。", alt.MinimumTotal)
		} else if alt.CurrentTotal > 0 {
			r.Text += fmt.Sprintf("食費の維持には合計%d円の追加手取りが必要です。予算内で不足を避ける場合は、%sです。", alt.CurrentTotal, dailySummary(alt.WithinDaily))
		} else {
			r.Text += "同じ日額で日末の不足はありません。"
		}
	}
	for _, b := range trial.Budgets {
		if b.Start != room.Start || b.End != room.End || (b.Category != "交際費" && b.Category != "日用品") {
			continue
		}
		if fresh {
			found := false
			for _, d := range rows {
				if d.ID == b.ID {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		r.DraftChoices = append(r.DraftChoices, "この案で"+b.Start+"の"+b.Category+"の上限は？")
	}
}
