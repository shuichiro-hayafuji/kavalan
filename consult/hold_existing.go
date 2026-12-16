package consult

import (
	"fmt"
	"regexp"
	"strings"
)

// HoldPreview は登録済みの予算の配分だけを扱う。金額は登録内容から決める。
type HoldPreview struct {
	Version, Category, Start, Mode, Payment string
	Scheduled                               bool
}
type BudgetHold struct {
	PreviousMode    string `json:",omitempty"`
	PreviousPayment string `json:",omitempty"`
	Mode            string `json:",omitempty"`
	Payment         string `json:",omitempty"`
	Date            string
	Remaining       int64
}

var holdChoice = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})からの(.+)の未配分予算を確保$`)
var holdCategory = regexp.MustCompile(`^未配分の(.+)を(?:確保|確保して|確保すると|確保したら|確保して試算)$`)

func (s Snapshot) holdQuestion(raw string, pending *HoldPreview) (Reply, bool, error) {
	q := HoldPreview{Version: s.Version}
	raw = strings.TrimRight(strings.TrimSpace(raw), "？?。")
	if request, ok := s.redistribution(raw, pending); ok {
		q = request
	} else if m := holdChoice.FindStringSubmatch(raw); m != nil {
		q.Start, q.Category = m[1], m[2]
	} else if m := holdCategory.FindStringSubmatch(raw); m != nil {
		q.Category = m[1]
	} else if raw != "未配分の予算を確認" {
		return Reply{}, false, nil
	}
	r, e := s.previewHold(q)
	return r, true, e
}

func (s Snapshot) holdDifference(b Budget, q HoldPreview) (Difference, error) {
	if b.Start > s.End || b.End < s.since() || b.Spent < 0 || b.Spent >= b.Limit {
		return Difference{}, ErrChange
	}
	h := &BudgetHold{Mode: q.Mode, Payment: q.Payment, Date: max(b.Start, s.since()), Remaining: b.Limit - b.Spent}
	switch {
	case q.Scheduled:
		if (b.Mode != "daily" && b.Mode != "dated") || q.Mode == "" {
			return Difference{}, ErrChange
		}
		h.PreviousMode, h.PreviousPayment = b.Mode, b.Payment
	case q.Mode == "":
		if b.Mode != "unknown" || b.Payment != "" {
			return Difference{}, ErrChange
		}
	default:
		if b.Mode != "hold" || b.Payment != "" || q.Mode == "hold" {
			return Difference{}, ErrChange
		}
	}
	return Difference{ID: b.ID, Category: b.Category, Start: b.Start, End: b.End, Before: b.Limit, After: b.Limit, Hold: h}, nil
}

func (s Snapshot) previewHold(q HoldPreview) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if q.Scheduled && q.Mode == "" || !q.Scheduled && q.Mode == "hold" {
		return Reply{}, ErrChange
	}
	switch q.Mode {
	case "", "choose", "daily", "unknown", "hold":
		if q.Payment != "" {
			return Reply{}, ErrChange
		}
	case "dated":
		if q.Payment != "" {
			if _, _, e := dates(q.Payment, q.Payment); e != nil {
				return Reply{}, ErrChange
			}
		}
	default:
		return Reply{}, ErrChange
	}
	if strings.TrimSpace(q.Category) != q.Category || q.Start != "" && q.Category == "" {
		return Reply{}, ErrChange
	}
	if q.Start != "" {
		if _, _, e := dates(q.Start, q.Start); e != nil {
			return Reply{}, ErrChange
		}
	}
	r := Reply{Version: s.Version, LocalPreview: true, holdLocal: true}
	var rows []Difference
	counts := map[string]int{}
	for _, b := range s.Budgets {
		if q.Category != "" && q.Category != b.Category || q.Start != "" && q.Start != b.Start {
			continue
		}
		d, e := s.holdDifference(b, q)
		if e != nil {
			continue
		}
		rows = append(rows, d)
		counts[b.Start+"からの"+b.Category]++
	}
	if len(rows) == 0 {
		r.Text = "対象期間に残額のある未配分予算はありません。"
		if q.Scheduled {
			r.Text = "日割りまたは一括で配分した予算に、変更できる残額がありません。"
		} else if q.Mode != "" {
			r.Text = "対象期間に配分を変更できる確保済みの予算はありません。"
		}
		return r, nil
	}
	if q.Scheduled && q.Category == "" && q.Mode == "choose" {
		r.Text = "変更する費目を選んでください。日割りと一括の予算が対象です。"
		seen := map[string]bool{}
		for _, d := range rows {
			if !seen[d.Category] {
				seen[d.Category] = true
				r.DraftChoices = append(r.DraftChoices, d.Category+"の予算配分を変更")
			}
		}
		return r, nil
	}
	if len(rows) != 1 || q.Category == "" {
		r.Text = "確保したい未配分予算を選んでください。まだ残高には反映していません。"
		if q.Scheduled {
			r.Text = "変更する予算の開始日を選んでください。選んだ期間だけを変更します。"
		} else if q.Mode != "" {
			r.Text = "配分を変更したい確保済みの予算を選んでください。"
		}
		ambiguous := false
		for _, d := range rows {
			label := d.Start + "からの" + d.Category
			if counts[label] > 1 {
				ambiguous = true
				continue
			}
			if q.Mode != "" {
				r.DraftChoices = append(r.DraftChoices, redistributionLabel(d, q.Mode, q.Payment))
			} else {
				r.DraftChoices = append(r.DraftChoices, label+"の未配分予算を確保")
			}
		}
		if ambiguous {
			r.Text += "同じ開始日と費目の予算が複数あるため、重複分は選択から除きました。"
		}
		return r, nil
	}
	d := rows[0]
	if q.Mode != "" {
		return s.previewRedistribution(r, d)
	}
	p, e := s.previousProposal(rows, nil)
	if e != nil {
		return Reply{}, e
	}
	r.Proposals = []Proposal{p}
	r.Text = fmt.Sprintf("%sの予算%d円から使用済みの%d円を引き、%sに残り%d円を確保する試算です。支払日は設定しません。まだ反映していません。", d.Category, d.Before, d.Before-d.Hold.Remaining, d.Hold.Date, d.Hold.Remaining)
	r.Sources = []Source{source("未配分予算の残額", d.Category+" ・ "+sourcePeriod(d.Start, d.End), "他の予算と入出金を維持し、残額を確保した場合の資金繰りと補填期限を比較します。")}
	return r, nil
}
