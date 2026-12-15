package consult

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 相談ごとの直前の差分だけを再計算する。回答文の数字は参照しない。
var previewFundingQuestion = regexp.MustCompile(`^(食費(?:を維持して|は維持して|はそのままで|を変えずに|を維持したまま)[、 ]*)?(この案|その案|変更案|この予算案|直前の案|([0-9]+)案目)?(?:だと|なら|では|で|の場合は?)?[、 ]*(見込み入金を(?:すべて)?除くと|確定入金だけなら)?(?:副業(?:の手取り)?(?:は|が)?(?:いつまでにいくら|いつまでに|いつから|いつ|いくら|どれくらい)必要(?:ですか)?|必要な手取りと入金期限(?:は|を教えて)?|副業の入金期限は)$`)

type fundingSelection struct {
	choiceKind, choiceValue string
	keepFood, exclude       bool
	available               string
	waitingDate             bool
	shift                   *cardShift
}

var fundingNumber = regexp.MustCompile(`^[0-9]+案目(?:で|を確認)?$`)

func (s Snapshot) previewFunding(question string, previous []string, pending *fundingSelection) (Reply, bool, error) {
	raw := strings.TrimRight(strings.TrimSpace(narrowNumbers(question)), "？?。")
	raw, kind, value := pending.revisionInput(raw)
	var requested string
	var shift *cardShift
	clearShift := pending != nil && pending.shift != nil && (raw == "カード払いをやめると" || raw == "カード払いを解除")
	if clearShift {
		raw = "この案で副業はいくら必要"
	}
	if card, plan := s.cardInput(raw, pending); card != nil {
		if plan == "" {
			var last historyItem
			if len(previous) == 0 || json.Unmarshal([]byte(previous[len(previous)-1]), &last) != nil || len(last.Alternatives) == 0 {
				return Reply{}, false, nil
			}
			plan = "この案"
		}
		shift = card
		raw = plan + "で副業はいくら必要"
	}
	if pending != nil && (raw == "見込み入金を含めると" || raw == "見込み入金を含めて再計算" || raw == "見込み入金を除くと") {
		updated := *pending
		updated.exclude = strings.Contains(raw, "除く")
		pending = &updated
		if updated.available != "" {
			requested = updated.available
		}
		raw = "副業はいくら必要"
	}
	if date := availabilityQuestion.FindStringSubmatch(raw); date != nil {
		requested = date[3]
		raw = date[1] + "で副業はいくら必要"
		if date[2] != "" {
			raw = date[1] + "で見込み入金を除くと副業はいくら必要"
		}
	} else if pending != nil && (pending.available != "" || pending.waitingDate) {
		if date := availabilityFollow.FindStringSubmatch(raw); date != nil {
			requested = date[1]
			raw = "副業はいくら必要"
		}
	}
	if pending != nil && fundingNumber.MatchString(raw) {
		raw = strings.Split(raw, "案目")[0] + "案目だと副業はいくら必要"
	}
	m := previewFundingQuestion.FindStringSubmatch(raw)
	if m == nil {
		return Reply{}, false, nil
	}
	var item historyItem
	if len(previous) > 0 {
		if err := json.Unmarshal([]byte(previous[len(previous)-1]), &item); err != nil {
			return Reply{}, true, err
		}
	}
	r := Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}
	opts := fundingSelection{keepFood: m[1] != "", exclude: m[4] != ""}
	if pending != nil {
		opts.keepFood = opts.keepFood || pending.keepFood
		opts.exclude = opts.exclude || pending.exclude
		opts.available = pending.available
		opts.waitingDate = pending.waitingDate
		if !clearShift && (requested != "" || m[3] != "" || m[2] == "") {
			opts.shift = pending.shift
		}
	}
	if shift != nil {
		opts.shift = shift
	}
	if requested != "" {
		opts.available = s.availableDay(requested)
		opts.waitingDate = opts.available == ""
	}
	if len(item.Alternatives) == 0 {
		if (opts.available != "" || opts.waitingDate) && m[2] == "" {
			r.pendingFunding = &opts
			day := opts.available
			if day == "" {
				r.Text = "見通しの範囲内で最短入金日を年月日で指定してください。"
				return r, true, nil
			}
			f, e := s.Funding(FundingRequest{Version: s.Version, AvailableFrom: day, ExcludeEstimatedIncome: opts.exclude})
			if e != nil {
				return Reply{}, true, e
			}
			r.Funding = []FundingResult{f}
			r.Text = "現行予算で試算しました。" + availabilitySummary(f.Proposed, day) + "副業の入金は登録していません。"
			if f.ExcludeEstimatedIncome {
				r.Text += "見込み入金を除いた場合の内訳です。"
			}
			r.Sources = append(r.Sources, source("副業の最短入金日", day, "現行予算の不足を最短入金日の前後に分けて集計。"))
			return r, true, nil
		}
		if m[2] == "" {
			return Reply{}, false, nil
		}
		r.Text = "直前の予算案がありません。先に変更したい費目と予算額を指定してください。"
		return r, true, nil
	}
	index := 0
	if m[3] != "" {
		n, err := strconv.Atoi(m[3])
		if err != nil || n < 1 || n > len(item.Alternatives) {
			index = -1
		} else {
			index = n - 1
		}
	} else if len(item.Alternatives) > 1 {
		index = -1
	}
	for i, diffs := range item.Alternatives {
		if index >= 0 && i != index {
			continue
		}
		input := Preview{Version: s.Version}
		for _, d := range diffs {
			limit := d.After
			input.Changes = append(input.Changes, Change{ID: d.ID, Limit: &limit})
		}
		c, e := s.Compare(input.Changes)
		if e != nil {
			return Reply{}, true, e
		}
		if len(item.Alternatives) == 1 {
			c.Daily = item.Daily
		}
		r.Proposals = append(r.Proposals, Proposal{Input: input, Result: c})
	}
	if kind != "" {
		opts.choiceKind, opts.choiceValue = kind, value
		r.pendingFunding = &opts
		r.CardPrompt = kind
		r.Text = value + "に変更するのは、カード払いの金額と手数料のどちらですか？"
		if kind == "date" {
			r.Text = value + "に変更するのは、カードの引落日と副業の最短入金日のどちらですか？"
		}
		return r, true, nil
	}
	if opts.waitingDate {
		r.pendingFunding = &opts
		r.Text = fmt.Sprintf("最短入金日を%s〜%sの範囲で、西暦を含む年月日で指定してください。", s.since(), s.End)
		return r, true, nil
	}
	if index < 0 {
		r.pendingFunding = &opts
		r.Text = "どの変更案の入金期限を確認しますか？ 表示した案から選んでください。"
		if opts.keepFood {
			r.Text += "食費は維持する条件です。"
		}
		if opts.exclude {
			r.Text += "見込み入金を除いて比較します。"
		}
		return r, true, nil
	}
	return s.compareProposalFunding(r, opts, index, len(item.Alternatives))
}

func (s Snapshot) compareProposalFunding(r Reply, opts fundingSelection, index, count int) (Reply, bool, error) {
	p := r.Proposals[0]
	c := p.Result
	if opts.keepFood {
		for _, d := range c.Differences {
			if d.Category == "食費" {
				r.Text = "直前の案は食費も変更しています。食費を維持する場合は、代わりに変更する費目と予算額を教えてください。"
				r.Proposals = nil
				return r, true, nil
			}
		}
	}
	r.pendingFunding = &opts
	f := FundingResult{AvailableFrom: opts.available, Version: s.Version, BudgetPreview: true, ExcludeEstimatedIncome: opts.exclude}
	a, b := c.Current, c.Proposed
	condition := fmt.Sprintf("見込み入金%d件を含む", c.Impact.EstimatedIncomes)
	if f.ExcludeEstimatedIncome {
		base, e := s.base()
		if e != nil {
			return Reply{}, true, e
		}
		f.ExcludedCount = omitEstimatedIncome(base, s.estimatedIncome(s.since(), s.End, ""))
		if a, e = s.scenario(base, nil, nil); e != nil {
			return Reply{}, true, e
		}
		if b, e = s.scenario(base, p.Input.Changes, nil); e != nil {
			return Reply{}, true, e
		}
		condition = fmt.Sprintf("両案から見込み入金%d件を除いた", f.ExcludedCount)
	}
	f.Current = summarizeFunding(a.Forecast, opts.available)
	f.Proposed = summarizeFunding(b.Forecast, opts.available)
	if opts.shift != nil {
		candidate := *opts.shift
		opts.shift = &candidate
		if message := s.shiftPreview(p, &f, opts.shift); message != "" {
			r.Text = message + "カード払いの試算は行っていません。"
			return r, true, nil
		}
	}
	r.Funding = []FundingResult{f}
	label := "変更案"
	if count > 1 {
		label = fmt.Sprintf("%d案目", index+1)
	}
	r.Text = fmt.Sprintf("%s場合、%sまでに必要な追加手取りは、現行予算で%d円、%sで%d円です。", condition, s.End, f.Current.Total, label, f.Proposed.Total)
	if opts.shift != nil {
		r.Text = condition + "場合の比較です。" + opts.shift.summary(f)
		if opts.available != "" {
			r.Text += fmt.Sprintf("最短入金日前の不足は%d円から%d円になります。", f.Current.BeforeAvailable, f.Proposed.BeforeAvailable)
		}
	}
	if opts.available != "" {
		r.Text += "変更案の内訳です。" + availabilitySummary(f.Proposed, opts.available)
		r.Sources = append(r.Sources, source("副業の最短入金日", opts.available, "前日までの不足を別途補い、当日の支払いに入金が間に合うと仮定。"))
	} else if first := f.Proposed.Deadlines; len(first) > 0 {
		r.Text += fmt.Sprintf("変更案ではまず%sまでに%d円の入金が必要です。", first[0].Date, first[0].Additional)
	} else {
		r.Text += "変更案では日末残高の不足による入金期限はありません。"
	}
	if risks := f.Proposed.DebitRisks; len(risks) > 0 {
		r.Text += fmt.Sprintf("ただし、%sは入金より出金が先だと、補填前に一時的に%d円不足します。", risks[0].Date, risks[0].Additional)
	}
	if opts.keepFood {
		r.Text += "食費は維持しています。"
	}
	if len(a.Undated)+len(b.Undated) > 0 {
		r.Text += "支払日未定の予算は除いています。"
	}
	for _, x := range c.Impact.Payments {
		if x.Outside {
			r.Text += "予測期間外の支払いは含めていません。"
			break
		}
	}
	r.Text += "予算は未反映で、副業の入金は登録していません。"
	if f.ExcludeEstimatedIncome {
		r.Text += "見込み入金の除外は入金期限の比較だけに適用し、予算案の残高には登録済みの入金を含めます。"
	}
	title := "現行予算と変更案の入金期限"
	if opts.shift != nil {
		title = "変更案のカード払い前後の入金期限"
	}
	r.Sources = append(r.Sources, source(title, sourcePeriod(s.since(), s.End), fmt.Sprintf("直前の%d案目の差分%d件を再計算。%s場合の日末不足を、期限ごとの追加額に分けて集計。", index+1, len(c.Differences), condition)))
	return r, true, nil
}
