package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var scopedQuestion = regexp.MustCompile(`^(?:([0-9]{4})年)?([0-9]{1,2})月引落の(.+?)の未確認分を別払いに(すると|して見込み入金も除くと)副業はいくら必要[？?。]?$`)

// 対象月の一部だけが予測期間に入る場合も、月の単位で年を特定する。
func paymentMonth(t consult.Turn, year, month string) string {
	if len(t.Start) < 7 || len(t.End) < 7 {
		return ""
	}
	first, _ := strconv.Atoi(t.Start[:4])
	last, _ := strconv.Atoi(t.End[:4])
	m, _ := strconv.Atoi(month)
	if m < 1 || m > 12 {
		return ""
	}
	var found string
	for y := first; y <= last; y++ {
		key := fmt.Sprintf("%04d-%02d", y, m)
		if key >= t.Start[:7] && key <= t.End[:7] && (year == "" || year == key[:4]) {
			if found != "" {
				return ""
			}
			found = key
		}
	}
	return found
}

var trialQuestion = regexp.MustCompile(`^` + dateToken + `に副業の手取り([0-9]+)円が入ったら(?:あといくら必要|足りる)[？?。]?$`)

var moveQuestion = regexp.MustCompile(`^(食費|日用品|交際費)(の|を)([0-9]+)円を` + dateToken + `(払い|引落)にしたら副業は[？?]?$`)

func fundingStep(t consult.Turn) (string, error) {
	q := strings.ReplaceAll(strings.TrimSpace(t.Question), ",", "")
	if m := scopedQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		month := paymentMonth(t, m[1], m[2])
		card := strings.TrimSpace(m[3])
		if month == "" || card == "" {
			return operation("Answer", "予測期間内の引落年月と登録カード名を指定してください。")
		}
		if len(t.History) == 0 {
			return operation("Funding", consult.FundingRequest{Version: t.Version, SeparatePendingCards: true, PendingScope: &consult.CardMonth{Card: card, Month: month}, ExcludeEstimatedIncome: m[4] == "して見込み入金も除くと"})
		}
		return fundingComparison(t.History[0].Result)
	}
	if m := trialQuestion.FindStringSubmatch(q); m != nil {
		day := consultationDate(t, m[1])
		n, err := strconv.ParseInt(m[2], 10, 64)
		if day == "" || err != nil || n <= 0 || n > 999999999 {
			return operation("Answer", "予測期間内の入金日と、1〜999,999,999円の手取り額を指定してください。")
		}
		if len(t.History) == 0 {
			return operation("Funding", consult.FundingRequest{Version: t.Version, AvailableFrom: day, TrialNet: &n})
		}
		return fundingComparison(t.History[0].Result)
	}
	switch strings.TrimRight(q, "？?。") {
	case "確認待ちの支出を含めると副業はいつまでにいくら必要", "確認待ちの支出を含めると副業はいくら必要", "確認待ちの支出を含めて見込み入金も除くと副業はいくら必要":
		if len(t.History) == 0 {
			return operation("Funding", consult.FundingRequest{Version: t.Version, IncludeAwaitingExpenses: true, ExcludeEstimatedIncome: strings.Contains(q, "見込み入金も除く")})
		}
		return fundingComparison(t.History[0].Result)
	case "未確認分を別払いにして見込み入金も除くと副業はいくら必要", "未確認分を別払いにすると副業はいくら必要":
		if len(t.History) == 0 {
			return operation("Funding", consult.FundingRequest{Version: t.Version, SeparatePendingCards: true, ExcludeEstimatedIncome: strings.Contains(q, "見込み入金も除く")})
		}
		return fundingComparison(t.History[0].Result)
	case "見込み入金をすべて除くと副業はいくら必要", "見込み入金がすべて入らなかったら副業はいくら必要", "確定入金だけなら副業はいくら必要":
		if len(t.History) == 0 {
			return operation("Funding", consult.FundingRequest{Version: t.Version, ExcludeEstimatedIncome: true})
		}
		return fundingComparison(t.History[0].Result)
	}
	if strings.Contains(q, "未確認分") {
		return operation("Answer", "引落月と登録カード名を指定してください。例「4月引落のデモの未確認分を別払いにすると副業はいくら必要？」")
	}
	if strings.Contains(q, "副業の手取り") {
		return operation("Answer", "登録済みの収入と重ならない追加の手取り額と入金日を教えてください。例「4月12日に副業の手取り3000円が入ったら足りる？」")
	}
	if m := delayQuestion.FindStringSubmatch(q); m != nil {
		return incomeStep(t, m)
	}
	if strings.Contains(q, "遅れ") || strings.Contains(q, "入らな") {
		return operation("Answer", "どの見込み入金ですか？ 例「4月15日の給与が4月18日に遅れたら副業はいくら必要？」")
	}
	if len(t.History) == 0 {
		switch strings.TrimRight(q, "？?。") {
		case "副業はいつまでにいくら必要", "副業はいくら必要", "副業はいつ必要", "副業はいつから必要":
			return operation("Funding", consult.FundingRequest{Version: t.Version})
		}
		m := moveQuestion.FindStringSubmatch(q)
		if m == nil {
			return operation("Answer", "「副業はいくら必要？」または「日用品の5200円を5月10日払いにしたら副業は？」と入力してください。最短入金日や手数料は資金繰り画面で指定できます。")
		}
		if consultationDate(t, m[4]) == "" {
			return operation("Answer", "予測期間内の引落日を指定してください。")
		}
		return operation("Query", consult.Query{Kind: "budgets", Category: m[1], Start: t.Start, End: t.Start})
	}
	var r consult.FundingResult
	last := t.History[len(t.History)-1]
	if e := json.Unmarshal([]byte(last.Result), &r); e != nil {
		return "", e
	}
	if len(r.Current.Periods) > 0 {
		if len(r.Moves) == 0 {
			return operation("Answer", "予算を含め、日末残高が不足する分を期限ごとに集計しました。")
		}
		return operation("Answer", "最初の期間の予算から、手数料なしで指定日に支払う場合を比較しました。")
	}
	var selection consult.Selection
	if e := json.Unmarshal([]byte(last.Result), &selection); e != nil {
		return "", e
	}
	m := moveQuestion.FindStringSubmatch(q)
	if m == nil {
		return "", consult.ErrStep
	}
	n, err := strconv.ParseInt(m[3], 10, 64)
	when := consultationDate(t, m[4])
	if when != "" && err == nil && n > 0 {
		for _, b := range selection.Budgets {
			end := b.End
			if b.Mode == "dated" {
				end = b.Payment
			}
			if b.Category == m[1] && b.Mode != "unknown" && n <= b.Limit-b.Spent && when > end {
				return operation("Funding", consult.FundingRequest{Version: t.Version, Moves: []consult.Deferral{{BudgetID: b.ID, Amount: n, Payment: when}}})
			}
		}
	}
	return operation("Answer", "未使用の予算額と、元の支払日または日割り最終日より後の引落日を確認してください。")
}

var delayQuestion = regexp.MustCompile(`^` + dateToken + `の(給与|賞与|業務委託報酬)が(?:` + dateToken + `に遅れたら|入らなかったら)、?副業はいくら必要[？?]?[。]?$`)

func incomeStep(t consult.Turn, m []string) (string, error) {
	original, after := consultationDate(t, m[1]), consultationDate(t, m[3])
	if original == "" || m[3] != "" && after <= original {
		return operation("Answer", "元の入金日と、それより後の入金日を予測期間内で指定してください。")
	}
	if len(t.History) == 0 {
		return operation("Query", consult.Query{Kind: "estimated_income", Category: m[2], Start: original, End: original})
	}
	if len(t.History) == 1 {
		var selection consult.Selection
		if err := json.Unmarshal([]byte(t.History[0].Result), &selection); err != nil {
			return "", err
		}
		if len(selection.Facts) != 1 {
			return operation("Answer", "該当する見込み入金を一つに特定できません。「副業と支払いを試算」から入金を選んでください。")
		}
		return operation("Funding", consult.FundingRequest{Version: t.Version, Delays: []consult.IncomeDelay{{FactID: selection.Facts[0].ID, Date: after, Exclude: m[3] == ""}}})
	}
	return fundingComparison(t.History[1].Result)
}

func fundingComparison(raw string) (string, error) {
	var r consult.FundingResult
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("予算込みで必要な手取りは、現行の%d円から試算では%d円になります。", r.Current.Total, r.Proposed.Total)
	if r.ExcludeEstimatedIncome {
		if r.ExcludedCount == 0 && !r.SeparatePendingCards && !r.IncludeAwaitingExpenses {
			return operation("Answer", "対象期間に除外する見込み入金はありません。予算込みの必要額と期限は現行と同じです。")
		}
		msg = fmt.Sprintf("見込み入金%d件をすべて除き、確定入金と生活費の予算を残しました。", r.ExcludedCount) + msg
	}
	if r.IncludeAwaitingExpenses {
		if r.PendingCount == 0 {
			msg = "今回の試算に加えられる確認待ちの支出はありません。" + msg
		} else {
			msg = fmt.Sprintf("確認待ちの支出%d件、計%d円を仮に含めました。", r.PendingCount, r.PendingAmount) + msg
		}
		if !r.ExcludeEstimatedIncome {
			msg += "見込み入金は含め、未確認の入金は除きました。"
		}

	}
	if r.SeparatePendingCards {
		if r.PendingCount == 0 {
			msg = "今回の試算で別払いにする未確認分はありません。" + msg
		} else {
			msg = fmt.Sprintf("未確認のカード利用%d件、計%d円を各引落予定日に別途支払うと仮定しました。", r.PendingCount, r.PendingAmount) + msg
		}
	}
	if scope := r.PendingScope; scope != nil {
		msg = fmt.Sprintf("%sの%s引落分だけを対象にしました。", scope.Card, scope.Month) + msg
	}
	if r.TrialNet != nil {
		early, later := r.Proposed.BeforeAvailable, r.Proposed.Total-r.Proposed.BeforeAvailable
		timing := ""
		switch {
		case early > 0 && later > 0:
			timing = fmt.Sprintf("入金日前に%d円、当日以降にさらに%d円の補填が必要です。", early, later)
		case early > 0:
			timing = fmt.Sprintf("入金日前に%d円の補填が必要です。これを確保できれば、当日以降に追加の補填は不要です。", early)
		case later > 0:
			timing = fmt.Sprintf("入金日前に不足はありません。当日以降にあと%d円必要です。", later)
		}
		msg = fmt.Sprintf("%sに副業の手取り%d円を追加で受け取ると仮定しました。", r.AvailableFrom, *r.TrialNet) + timing + msg
	}
	if len(r.Proposed.Deadlines) > 0 {
		if r.IncludeAwaitingExpenses {
			first := r.Proposed.Deadlines[0]
			msg += fmt.Sprintf("最初の不足日である%sまでに%d円が必要です。", first.Date, first.Additional)
			if d := r.FirstIncrease; d != nil {
				msg += fmt.Sprintf("必要額が最初に増えるのは%sで、その日までに現行より%d円多く必要です。", d.Date, d.Extra)
			}
		} else {
			msg += "試算後の最初の不足日は" + r.Proposed.Deadlines[0].Date + "です。"
		}
	} else {
		msg += "試算後の日末残高に不足はありません。"
	}
	return operation("Answer", msg+"登録済みの入出金と予算は変更していません。")
}
