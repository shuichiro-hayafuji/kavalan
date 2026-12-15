package consult

import (
	"fmt"
	"regexp"
)

var redistributeQuestion = regexp.MustCompile(`^(?:([0-9]{4}-[0-9]{2}-[0-9]{2})からの)?確保済みの(.+?)を(変更|日割り|未配分に戻す|指定日に一括|(` + availabilityDate + `)に一括)(?:にして|で試算|にする)?$`)

func (s Snapshot) redistribution(raw string, pending *HoldPreview) (HoldPreview, bool) {
	q := HoldPreview{Version: s.Version, Mode: "choose"}
	if raw == "確保済みの予算を変更" {
		return q, true
	}
	if pending != nil {
		if m := availabilityFollow.FindStringSubmatch(narrowNumbers(raw)); m != nil {
			q = *pending
			q.Payment = s.availableDay(m[1])
			return q, true
		}
	}
	m := redistributeQuestion.FindStringSubmatch(raw)
	if m == nil {
		return HoldPreview{}, false
	}
	q.Start, q.Category = m[1], m[2]
	switch m[3] {
	case "変更":
	case "日割り":
		q.Mode = "daily"
	case "未配分に戻す":
		q.Mode = "unknown"
	default:
		q.Mode = "dated"
		if m[4] != "" {
			q.Payment = s.availableDay(m[4])
		}
	}
	return q, true
}

func redistributionLabel(d Difference, mode, payment string) string {
	action := map[string]string{"choose": "変更", "daily": "日割り", "unknown": "未配分に戻す", "dated": "指定日に一括"}[mode]
	if mode == "dated" && payment != "" {
		action = payment + "に一括"
	}
	return d.Start + "からの確保済みの" + d.Category + "を" + action
}

func (s Snapshot) validRedistribution(d Difference) bool {
	h := d.Hold
	switch h.Mode {
	case "daily":
		return h.Payment == "" && d.End <= s.End
	case "unknown":
		return h.Payment == ""
	case "dated":
		_, _, e := dates(h.Date, h.Payment)
		return e == nil && h.Payment <= s.End
	}
	return false
}

func (s Snapshot) previewRedistribution(r Reply, d Difference) (Reply, error) {
	h := d.Hold
	r.Text = fmt.Sprintf("%sの確保済みの残額は%d円です。", d.Category, h.Remaining)
	if h.Mode == "choose" {
		r.Text += "配分方法を選んでください。登録済みの購入や請求は変わりません。"
		for _, mode := range []string{"daily", "dated", "unknown"} {
			r.DraftChoices = append(r.DraftChoices, redistributionLabel(d, mode, ""))
		}
		return r, nil
	}
	if !s.validRedistribution(d) {
		if h.Mode != "dated" {
			r.Text += "日割りには予算の最終日までの見通しが必要です。"
			return r, nil
		}
		r.Text += fmt.Sprintf("一括で計上する日を%s〜%sの範囲で入力してください。年月日は YYYY-MM-DD 形式で指定できます。", h.Date, s.End)
		r.holdDate = &HoldPreview{Version: s.Version, Category: d.Category, Start: d.Start, Mode: "dated"}
		return r, nil
	}
	switch h.Mode {
	case "daily":
		a, b, _ := dates(h.Date, d.End)
		r.Text += "日割りにすると、" + dailySummary(dailyRates(a, b, h.Remaining)) + "です。"
	case "dated":
		r.Text += h.Payment + "に予算残を一括で計上します。実際の引落予定は作成しません。"
	case "unknown":
		r.Text += "未配分に戻すと残額は計算外になります。表示上の余力が増えても、支出がなくなるわけではありません。"
	}
	r.Text += "まだ反映していません。"
	p, e := s.previousProposal([]Difference{d}, nil)
	if e != nil {
		return Reply{}, e
	}
	r.Proposals = []Proposal{p}
	r.Sources = []Source{source("確保済み予算の配分", d.Category+" ・ "+sourcePeriod(d.Start, d.End), "登録済みの予算額、使用済み額、購入と引落を維持して補填期限を比較します。")}
	return r, nil
}
