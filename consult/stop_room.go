package consult

import (
	"fmt"
	"strings"
)

func stopBudgetLabel(category, start string) string {
	if start != "" {
		start += "の"
	}
	suffix := "の上限は？"
	if category == "食費" {
		suffix = "の日額は？"
	}
	return "解約後の" + start + category + suffix
}

func (r *Reply) stopBudgetChoices(s Snapshot) {
	if len(r.Rooms) == 0 && r.stopView.room.Category != "" {
		return
	}
	q := r.stopView.room
	if q.Category == "" {
		r.SpendingChoices = append(r.SpendingChoices, stopBudgetLabel("食費", ""))
		return
	}
	for _, cat := range []string{"食費", "日用品", "交際費"} {
		if cat != q.Category {
			r.SpendingChoices = append(r.SpendingChoices, stopBudgetLabel(cat, ""))
		}
	}
	var prev, next string
	for _, b := range s.Budgets {
		if b.Category != q.Category || b.End < s.since() || b.Start > s.End {
			continue
		}
		if b.Start < q.Start && b.Start > prev {
			prev = b.Start
		}
		if b.Start > q.Start && (next == "" || b.Start < next) {
			next = b.Start
		}
	}
	for _, start := range []string{prev, next} {
		if start != "" {
			r.SpendingChoices = append(r.SpendingChoices, stopBudgetLabel(q.Category, start))
		}
	}
}

func (s Snapshot) followStopRoom(v *stopView, raw string) (Reply, bool, error) {
	if v == nil {
		return Reply{}, false, nil
	}
	input := strings.TrimPrefix(keepFoodPrefix.ReplaceAllString(narrowNumbers(raw), ""), "解約後の")
	q, ok := draftTarget(input)
	if !ok {
		return Reply{}, false, nil
	}
	q.Version = s.Version
	r, e := s.stopRoom(v, q)
	return r, true, e
}

func (s Snapshot) stopRoom(v *stopView, q DraftRoomRequest) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if q.Category != "食費" && q.Category != "日用品" && q.Category != "交際費" {
		return Reply{}, ErrStep
	}
	if q.Start == "" {
		q.Start = v.room.Start
	}
	next := *v
	r := Reply{Version: s.Version, LocalPreview: true, stopCompared: true, stopView: &next}
	var target *Budget
	for i := range s.Budgets {
		b := &s.Budgets[i]
		if b.Category != q.Category || b.End < s.since() || b.Start > s.End {
			continue
		}
		if q.Start != "" && q.Start != b.Start || q.Start == "" && b.Start > s.since() {
			continue
		}
		if target != nil {
			r.Text = "同じ期間に複数の予算があります。予算の内訳を確認してください。"
			return r, nil
		}
		target = b
	}
	if target == nil {
		next.room = q
		r.Text = q.Category + "の対象期間の予算が見つかりません。設定済みの開始日を指定してください。"
		for _, b := range s.Budgets {
			if b.Category == q.Category && b.End >= s.since() && b.Start <= s.End && len(r.SpendingChoices) < 6 {
				r.SpendingChoices = append(r.SpendingChoices, stopBudgetLabel(q.Category, b.Start))
			}
		}
		return r, nil
	}
	q.Start = target.Start
	next.room = q
	if target.End > s.End || target.Mode == "dated" && (target.Payment > s.End || target.Payment < s.since() && s.ForecastStart == "") {
		r.Text = q.Category + "の対象期間か支払日が見通しの範囲外です。別の期間を指定してください。"
		return r, nil
	}
	if target.Mode != "daily" && target.Mode != "dated" && target.Mode != "hold" {
		r.Text = q.Category + "の支払日が未定です。日割りか支払日を指定してから確認してください。"
		return r, nil
	}
	if q.Category != "食費" {
		food := 0
		for _, b := range s.Budgets {
			if b.Category == "食費" && b.Start == target.Start && b.End == target.End && (b.Mode == "daily" || b.Mode == "hold" || b.Mode == "dated" && b.Payment <= s.End && (b.Payment >= s.since() || s.ForecastStart != "")) {
				food++
			}
		}
		if food != 1 {
			r.Text = sourcePeriod(target.Start, target.End) + "の食費を確保できるか確認できません。先に同じ期間の食費予算と支払方法を確認してください。"
			return r, nil
		}
	}
	room, e := s.spendingLimit(RoomRequest{s.Version, target.ID}, &fundingSelection{exclude: next.exclude, stopOmit: v.result.omit})
	if e != nil {
		return Reply{}, e
	}
	room.Draft = true
	r.Rooms = []SpendingRoom{room}
	scope := "見込み入金を含む"
	if next.exclude {
		scope = "見込み入金を除外"
	}
	r.Text = fmt.Sprintf("%sを%sまで利用する試算（%s）。\n%sの%s", strings.Join(next.names, "、"), v.result.Cutoff, scope, sourcePeriod(room.Start, room.End), room.Category)
	if q.Category == "食費" {
		if room.Mode == "daily" {
			r.Text += "を維持すると、" + dailySummary(room.BudgetDaily) + "です。"
		} else if room.Mode == "hold" {
			r.Text += fmt.Sprintf("は残り%d円をまとめて確保します。", room.Remaining)
		} else {
			r.Text += fmt.Sprintf("は%sに残り%d円を一括で支払う予定です。", room.Payment, room.Remaining)
		}
		if room.CurrentTotal > 0 {
			r.Text += fmt.Sprintf("最初の不足日は%sで、%sまでに合計%d円の追加手取りが必要です。", room.CurrentDeadline, room.Through, room.CurrentTotal)
		} else {
			r.Text += "見通しの期間内に日末の不足はありません。"
		}
	} else {
		r.Text += "を調整し、食費とほかの予算を維持します。"
		if room.Feasible {
			r.Text += fmt.Sprintf("予算内であと%d円使えます。", room.WithinBudget)
		} else {
			r.Text += fmt.Sprintf("残りを使わなくても%d円の追加手取りが必要です。", room.MinimumTotal)
		}
	}
	if gaps := s.categoryGaps(Query{Start: s.since(), End: s.End, Category: "食費"}); len(gaps) > 0 {
		r.Text += "食費が未設定の期間は計算に含めていません。"
	}
	r.Text += "契約、予定、予算は変更していません。"
	r.Sources = []Source{source("解約後の生活費", sourcePeriod(s.since(), s.End), r.Text)}
	return r, nil
}
