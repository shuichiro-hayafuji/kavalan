package consult

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// BundleOverlap は別払いかどうかの判断を、照合した版と予定に結び付ける。
type BundleOverlap struct {
	Options []BundleLink `json:",omitempty"`
	Token   string
	Reasons []string
}

func (s Snapshot) bundleOverlap(in ScheduleInput, lines []Allocation) (*BundleOverlap, error) {
	var reasons []string
	selected := map[string]bool{}
	for _, r := range in.Rules {
		selected[r.ID] = true
	}
	seen := map[[2]string]bool{}
	add := func(id string, a Allocation, otherID, label, name, card, date string, amount int64) {
		k := [2]string{id, otherID}
		if seen[k] || seen[[2]string{otherID, id}] {
			return
		}
		reason := ""
		switch {
		case norm(a.Category) == norm(name):
			reason = "費目名が一致"
		case a.Yen == amount && card != "" && a.Card == card:
			reason = "カードと金額が一致"
		case a.Yen == amount && a.Payment == date:
			reason = "引落日と金額が一致"
		default:
			return
		}
		seen[k] = true
		reasons = append(reasons, fmt.Sprintf("%s（%s %d円）と%s「%s」（%s %d円）は%s", a.Category, strings.TrimSpace(a.Card+" "+a.Payment), -a.Yen, label, name, strings.TrimSpace(card+" "+date), -amount, reason))
	}
	// 利用キーの末尾は「/YYYY-MM」。同一の予定どうしは最初の一致だけを示す。
	for _, a := range lines {
		id := a.Key[:len(a.Key)-8]
		parent := in.bundles[id]
		if parent == "" || a.Payment < s.since() {
			continue
		}
		for _, b := range lines {
			other := b.Key[:len(b.Key)-8]
			if in.bundles[other] == parent || b.Yen >= 0 || b.Payment < s.since() || a.Use[:7] != b.Use[:7] && a.Payment != b.Payment {
				continue
			}
			label := "登録済みの予定"
			if selected[other] {
				label = "今回の別の候補"
			}
			add(id, a, other, label, b.Category, b.Card, b.Payment, b.Yen)
		}
		for _, f := range s.Facts {
			if managedID(f.ID) || strings.HasPrefix(f.ID, "csv/") || f.Yen == nil || *f.Yen >= 0 || len(f.Date) != 10 || f.Date < s.since() || s.Evidence[f.ID].Included || f.Date[:7] != a.Payment[:7] {
				continue
			}
			add(id, a, "fact:"+f.ID, "登録済みの出金", f.Category, "", f.Date, *f.Yen)
		}
		if len(reasons) > 100 {
			return nil, fmt.Errorf("%w（重複候補が多いため、対象を分けてください）", ErrSchedule)
		}
	}
	if len(reasons) == 0 {
		return nil, nil
	}
	var options []BundleLink
	used := map[string]bool{}
	for _, link := range s.Schedule.BundleLinks {
		used[link.Rule] = true
	}
	for _, part := range in.Rules {
		if in.bundles[part.ID] == "" {
			continue
		}
		for _, old := range s.Schedule.Rules {
			if !seen[[2]string{part.ID, old.ID}] || used[old.ID] || !sameMonthlyPayment(part, old) {
				continue
			}
			// カード以外は支払元を確認できた場合だけ既存の予定を使える。
			if part.Card == "" && (in.sources[part.ID] == "" || in.sources[part.ID] != s.Schedule.MonthlySources[old.ID]) {
				continue
			}
			label := fmt.Sprintf("%s（%d円）に「%s」を使う（%sから毎月）", part.Category, -part.Yen, old.Category, old.First)
			options = append(options, BundleLink{Part: part.ID, Rule: old.ID, Label: label})
		}
	}
	data, err := json.Marshal([]any{s.Version, in.Rules, reasons, options})
	if err != nil {
		return nil, err
	}
	return &BundleOverlap{Options: options, Token: sum(data), Reasons: reasons}, nil
}

// BundleLink は登録時の対応を保持する。以後の金額と終了日は既存の予定に従う。
type BundleLink = domain.BundleLink

func sameMonthlyPayment(part, old Series) bool {
	if old.Every != 1 || old.Yen != part.Yen || old.Card != part.Card || old.MonthsLater != part.MonthsLater || old.PaymentDay != part.PaymentDay || old.Last != "" || old.First > part.First || old.First[8:] != part.First[8:] || len(old.ByMonth) > 0 {
		return false
	}
	for month := range old.Exceptions {
		if month >= part.First[:7] {
			return false
		}
	}
	return true
}

func (data *ScheduleData) reuseParts(reuse map[string]string, overlap *BundleOverlap) ([]BundleLink, error) {
	if overlap == nil {
		return nil, ErrSchedule
	}
	used := map[string]bool{}
	var links []BundleLink
	for _, option := range overlap.Options {
		if reuse[option.Part] != option.Rule {
			continue
		}
		if used[option.Rule] {
			return nil, ErrSchedule
		}
		used[option.Rule] = true
		links = append(links, option)
	}
	if len(links) != len(reuse) {
		return nil, ErrSchedule
	}
	data.Rules = slices.DeleteFunc(data.Rules, func(r Series) bool { _, ok := reuse[r.ID]; return ok })
	data.BundleLinks = append(data.BundleLinks, links...)
	return links, nil
}
