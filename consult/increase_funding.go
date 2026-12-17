package consult

import (
	"fmt"
	"slices"
	"strings"
)

const increaseNeed = "増額の支払日までに副業はいくら必要？"

type increaseDates struct {
	trial              *int64
	held, distinct     bool
	dates              []string
	through, available string
	waiting            bool
	pending            bool
}

func (r *Reply) offerIncreaseFunding(report *IncreaseReport) {
	if report == nil || len(report.Items) == 0 {
		return
	}
	days := &increaseDates{}
	for _, x := range report.Items {
		days.pending = days.pending || x.Undated > 0
		for _, p := range x.Payments {
			if p.Pending {
				days.pending = true
				continue
			}
			days.dates = append(days.dates, p.Date)
		}
	}
	slices.Sort(days.dates)
	days.dates = slices.Compact(days.dates)
	r.increaseDays = days
	if len(days.dates) > 0 {
		r.DraftChoices = append(r.DraftChoices, increaseNeed)
	}
}

func increaseDateOption(date string) string { return date + "の引落までの必要手取り" }

func (s Snapshot) increaseFunding(days *increaseDates, raw string) (Reply, bool, error) {
	if days == nil {
		return Reply{}, false, nil
	}
	// 相談履歴が共有する直前の選択は変更しない。
	state := *days
	days = &state
	r := Reply{Version: s.Version, LocalPreview: true, increaseLocal: true, increaseDays: days}
	value := ""
	normalized := narrowNumbers(raw)
	retry := false
	if m := netOnDay.FindStringSubmatch(normalized); m != nil && m[1] == "" {
		n := cardAmount(m[3])
		days.trial, days.held, days.distinct = &n, false, false
		value = m[2]
	} else if m := netOnly.FindStringSubmatch(normalized); m != nil {
		n := cardAmount(m[1])
		days.trial, days.held, days.distinct = &n, false, false
		retry = true
	} else if days.trial != nil && (raw == "仮の副業入金を解除" || raw == "副業入金なしで再計算") {
		days.trial, days.held, days.distinct = nil, false, false
		retry = true
	} else if days.held && raw == "別の収入として再試算" {
		days.distinct = true
		retry = true
	} else if m := availabilityQuestion.FindStringSubmatch(normalized); m != nil && m[1] == "" {
		value = m[3]
	} else if m := availabilityFollow.FindStringSubmatch(normalized); m != nil && (days.waiting || days.through != "") {
		value = m[1]
	}
	if days.trial != nil && *days.trial <= 0 {
		days.trial = nil
		r.Text = "副業の手取りは1円以上で指定してください。"
		return r, true, nil
	}
	if value != "" {
		days.held, days.distinct = false, false
		day := s.availableDay(value)
		if day == "" {
			days.available = ""
			days.waiting = true
			r.Text = fmt.Sprintf("副業の最短入金日を%s〜%sの範囲で、年を含めて指定してください。", s.since(), s.End)
			return r, true, nil
		}
		days.available, days.waiting = day, false
		retry = true
	}
	if retry {
		if days.trial != nil && days.available == "" {
			days.waiting = true
			r.Text = "副業の手取りをいつ受け取る見込みですか？"
			return r, true, nil
		}
		raw = strings.TrimSuffix(increaseNeed, "？")
		if days.through != "" {
			raw = increaseDateOption(days.through)
		}
	}
	through := ""
	switch raw {
	case strings.TrimSuffix(increaseNeed, "？"), "その日までに副業はいくら必要", "支払日までにいくら必要", "その日までにいくら必要", "その支払日までの必要手取り", "支払日までの必要手取り":
		switch len(days.dates) {
		case 0:
			r.Text = "対象期間内に計算に使える増額の支払日がありません。未確認の請求や予測期間を確認してください。"
			return r, true, nil
		case 1:
			through = days.dates[0]
		default:
			r.Text = "どの引落日までの資金繰りを確認しますか？ 金額は各日までの累計です。"
			if days.pending {
				r.Text += "未確認分の支払日は選択肢から除いています。"
			}
			for _, date := range days.dates {
				r.DraftChoices = append(r.DraftChoices, increaseDateOption(date))
			}
			return r, true, nil
		}
	default:
		for _, date := range days.dates {
			if raw == increaseDateOption(date) {
				through = date
				break
			}
		}
		if through == "" {
			if strings.HasSuffix(raw, increaseDateOption("")) {
				r.Text = "その日は直前に確認した増額の引落日に含まれていません。"
				for _, date := range days.dates {
					r.DraftChoices = append(r.DraftChoices, increaseDateOption(date))
				}
				return r, true, nil
			}
			return Reply{}, false, nil
		}
	}
	// 入出金と購入の整合性は元の期間で検証し、日割り予算の対象日数を変えずに集計の末日だけを絞る。
	base, e := s.base()
	if e != nil {
		return Reply{}, true, e
	}
	if through < s.since() || through > s.End {
		return Reply{}, true, ErrStale
	}
	days.through = through
	f := FundingResult{Version: s.Version, Through: through, AvailableFrom: days.available, AvailableUntil: s.End}
	// 見込み入金を除く前に一度だけ重複を判定する。両案で同じ手取りを仮定する。
	if days.trial != nil {
		if days.available == "" {
			days.waiting = true
			r.Text = "副業の手取りをいつ受け取る見込みですか？"
			return r, true, nil
		}
		if days.available < s.since() || days.available > s.End {
			return Reply{}, true, ErrChange
		}
		preview, e := s.previewInputs(base, FundingRequest{TrialNet: days.trial, AvailableFrom: days.available}, days.distinct, &f)
		if e != nil {
			return Reply{}, true, e
		}
		base = preview.Events
		days.held = f.HeldTrial != nil
	}
	s.End = through
	current, e := s.scenario(base, nil, nil)
	if e != nil {
		return Reply{}, true, e
	}
	f.CurrentUndated, f.ProposedUndated = len(current.Undated), len(current.Undated)
	f.UnknownFacts, f.Unknown = s.unknownCounts()
	f.Current = summarizeFunding(current.Forecast, days.available)
	f.Proposed = f.Current
	f.ExcludedCount = omitEstimatedIncome(base, s.estimatedIncome(s.since(), through, ""))
	if f.ExcludedCount > 0 {
		without, e := s.scenario(base, nil, nil)
		if e != nil {
			return Reply{}, true, e
		}
		f.ExcludeEstimatedIncome = true
		f.Proposed = summarizeFunding(without.Forecast, days.available)
		f.FirstIncrease = firstFundingIncrease(f.Current, f.Proposed)
	}
	r.Funding = []FundingResult{f}
	r.Text = fmt.Sprintf("%sの引落までに家計全体で必要な追加手取りは%d円です。", through, f.Current.Total)
	if f.TrialNet != nil {
		r.Text = fmt.Sprintf("%sに副業の手取り%d円を一度受け取ると、%sの引落までに残る不足は%d円です。", days.available, *f.TrialNet, through, f.Current.Total)
		if f.ExcludedCount > 0 {
			r.Text += "見込み入金を除く場合にも、この仮入金は残します。"
		}
	} else if f.HeldTrial != nil {
		r.Text = fmt.Sprintf("%sに同額の入金があるため、副業の手取り%d円は加算を保留しました。", days.available, *f.HeldTrial) + r.Text
	}
	if len(f.Current.Deadlines) > 0 {
		first := f.Current.Deadlines[0]
		r.Text += fmt.Sprintf("最初の期限は%sで、%d円必要です。", first.Date, first.Additional)
	}
	if f.ExcludedCount > 0 {
		r.Text += fmt.Sprintf("見込み入金を除くと累計%d円です。", f.Proposed.Total)
	}
	if days.available != "" {
		r.Text += availabilitySummary(f.Current, days.available)
		if f.ExcludedCount > 0 {
			r.Text += fmt.Sprintf("見込み入金を除く場合、前日までに別途%d円、当日以降に追加で%d円が必要です。", f.Proposed.BeforeAvailable, f.Proposed.Total-f.Proposed.BeforeAvailable)
		}
		if days.available > through {
			r.Text += "副業の入金はこの引落には間に合いません。"
		}
	}
	if len(f.Current.DebitRisks) > 0 || len(f.Proposed.DebitRisks) > 0 {
		r.Text += "同じ日の出金が入金より早い場合は、前日までに必要な残高も確認してください。"
	}
	if days.pending {
		r.Text += "未確認の増額分は計算外です。"
	}
	r.Sources = []Source{source("増額の引落までの資金繰り", sourcePeriod(s.since(), through), "登録済みの入出金と生活費の予算を使い、各日の日末残高から補填期限を計算しました。計上済みの増額分は重ねて引いていません。副業の入金は登録しません。")}
	for _, date := range days.dates {
		if date != through {
			r.DraftChoices = append(r.DraftChoices, increaseDateOption(date))
		}
	}
	return r, true, nil
}
