package consult

import "fmt"

// StopIncome は継続・終了のどちらからも同じ見込み入金を除いた結果。
type StopIncome struct {
	Count         int
	Before, After *StopBalance
	FirstIncrease *FundingIncrease `json:",omitempty"`
}

// 家計の版と会話の版を確認した上で、直前の試算結果だけを切り替える。
type stopView struct {
	room    DraftRoomRequest
	names   []string
	result  *StopResult
	exclude bool
}

const stopExclude = "見込み入金を除くと？"
const stopInclude = "見込み入金を含めると？"

func (r *Reply) stopIncomeChoice(s Snapshot) {
	if r.allocation != nil {
		return
	}
	v := r.stopView
	if v != nil {
		r.stopBudgetChoices(s)
		r.SpendingChoices = append(r.SpendingChoices, "解約後の日用品と交際費の配分は？")
	}
	if v == nil || v.result.WithoutIncome == nil {
		return
	}
	choice := stopExclude
	if v.exclude {
		choice = stopInclude
	}
	r.SpendingChoices = append([]string{choice}, r.SpendingChoices...)
}

func (v *stopView) follow(raw string, recurring recurringContext) (Reply, bool) {
	if v == nil {
		return Reply{}, false
	}
	next := *v
	switch raw {
	case "見込み入金を除くと", "見込み入金なしなら", "見込み入金をすべて除くと", "見込み入金を除いて再計算", "見込み入金を除くと副業はいくら必要":
		next.exclude = true
	case "見込み入金を含めると", "見込み入金を含めて再計算", "見込み入金を戻すと":
		next.exclude = false
	default:
		return Reply{}, false
	}
	o := next.result
	alt := o.WithoutIncome
	req := StopTogether{Categories: next.names, Start: o.Cutoff, End: o.Through}
	r := Reply{LocalPreview: true, recurring: recurring, stopCompared: true, stopView: &next, groupStop: len(next.names) > 1}
	r.Text = req.description(o, next.exclude)
	if alt == nil {
		r.Text = "除外できる見込み入金はありません。試算結果は変わりません。\n" + r.Text
	} else {
		summary := fmt.Sprintf("解約後に必要な手取りは、見込み入金を含めると%d円、除くと%d円です。", o.After.Funding, alt.After.Funding)
		if d := alt.FirstIncrease; d != nil {
			summary += fmt.Sprintf("入金を見込まない場合、%sまでに必要な累計が%d円から%d円に増えます（追加%d円）。", d.Date, d.Current, d.Proposed, d.Extra)
		}
		condition := "見込み入金を含めた場合"
		if next.exclude {
			condition = "見込み入金を除いた場合"
		}
		r.Text = summary + "\n\n" + condition + "\n" + r.Text
	}
	r.Sources = []Source{source("解約後の見込み入金の比較", "最終利用日 "+o.Cutoff+" ・ "+o.Through+"まで", r.Text)}
	return r, true
}
