package consult

import (
	"fmt"
	"slices"
	"strings"
)

const increaseNeed = "増額の支払日までに副業はいくら必要？"

type increaseDates struct {
	dates   []string
	pending bool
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
	r := Reply{Version: s.Version, LocalPreview: true, increaseLocal: true, increaseDays: days}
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
	s.End = through
	current, e := s.scenario(base, nil, nil)
	if e != nil {
		return Reply{}, true, e
	}
	f := FundingResult{Version: s.Version, Through: through, CurrentUndated: len(current.Undated), ProposedUndated: len(current.Undated)}
	f.UnknownFacts, f.Unknown = s.unknownCounts()
	f.Current = summarizeFunding(current.Forecast, "")
	f.Proposed = f.Current
	f.ExcludedCount = omitEstimatedIncome(base, s.estimatedIncome(s.since(), through, ""))
	if f.ExcludedCount > 0 {
		without, e := s.scenario(base, nil, nil)
		if e != nil {
			return Reply{}, true, e
		}
		f.ExcludeEstimatedIncome = true
		f.Proposed = summarizeFunding(without.Forecast, "")
		f.FirstIncrease = firstFundingIncrease(f.Current, f.Proposed)
	}
	r.Funding = []FundingResult{f}
	r.Text = fmt.Sprintf("%sの引落までに家計全体で必要な追加手取りは%d円です。", through, f.Current.Total)
	if len(f.Current.Deadlines) > 0 {
		first := f.Current.Deadlines[0]
		r.Text += fmt.Sprintf("最初の期限は%sで、%d円必要です。", first.Date, first.Additional)
	}
	if f.ExcludedCount > 0 {
		r.Text += fmt.Sprintf("見込み入金を除くと累計%d円です。", f.Proposed.Total)
	}
	if len(f.Current.DebitRisks) > 0 {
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
