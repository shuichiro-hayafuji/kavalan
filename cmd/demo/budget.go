package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 模擬応答で解釈できる日付と直前の単一案だけを採用する。
func budgetContext(t consult.Turn) (day, question, prior string, ok bool) {
	q := strings.ReplaceAll(t.Question, ",", "")
	dates := calendar.FindAllString(q, -1)
	if len(dates) > 1 {
		return
	}
	if len(dates) == 1 {
		day = consultationDate(t, dates[0])
		if day == "" {
			return
		}
		q = calendar.ReplaceAllString(q, "")
	} else {
		day = t.Start
		if len(t.Previous) > 0 {
			var prev struct {
				Alternatives [][]consult.Difference
				Daily        *consult.DailyConversion
			}
			cleaned := strings.Trim(strings.TrimSpace(q), "。？?")
			for _, prefix := range []string{"では", "じゃあ", "それなら"} {
				if strings.HasPrefix(cleaned, prefix) {
					cleaned = strings.TrimLeft(strings.TrimPrefix(cleaned, prefix), "、 　")
					break
				}
			}
			cleaned = strings.TrimSuffix(strings.TrimSuffix(cleaned, "なら"), "円")
			if cleaned != "" && amount.FindString(cleaned) == cleaned && json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &prev) == nil && prev.Daily == nil && len(prev.Alternatives) == 1 && len(prev.Alternatives[0]) == 1 {
				diff := prev.Alternatives[0][0]
				prior = diff.ID
				day = max(diff.Start, t.Start)
			}
		}
	}
	if strings.ContainsAny(q, "年月") || strings.Contains(q, "来期") || strings.Contains(q, "次の期間") {
		return
	}
	return day, q, prior, true
}

func protected(q, category string) bool {
	for _, suffix := range []string{"は維持", "を維持", "はそのまま", "は変えず", "を変えず", "は守", "を守", "は固定", "を固定"} {
		if strings.Contains(q, category+suffix) {
			return true
		}
	}
	return false
}

func comparePeriods(q string) bool {
	return strings.Contains(q, "今月") && (strings.Contains(q, "翌月") || strings.Contains(q, "来月")) && !strings.Contains(q, "再来月") && strings.Count(q, "月") == 2 && !strings.Contains(q, "年")
}

func policyQuestion(q string) bool {
	return !amount.MatchString(calendar.ReplaceAllString(q, "")) && (comparePeriods(q) || strings.Contains(q, "方針") || strings.Contains(q, "予算") || strings.Contains(q, "いくら使える"))
}

func dateOnlyFollowup(q string) bool {
	if len(calendar.FindAllString(q, -1)) != 1 {
		return false
	}
	q = strings.TrimSpace(q)
	for _, prefix := range []string{"じゃあ", "では", "それなら"} {
		q = strings.TrimLeft(strings.TrimPrefix(q, prefix), "、 ")
	}
	if calendar.FindStringIndex(q)[0] != 0 {
		return false
	}
	switch strings.Trim(calendar.ReplaceAllString(q, ""), "？?。 ") {
	case "は", "なら", "だと", "では", "はどう", "はどうなる":
		return true
	}
	return false
}

// 連続する日付だけの追質問では、その直前の方針照会から費目を引き継ぐ。
func policyFollowup(t consult.Turn) string {
	if !dateOnlyFollowup(t.Question) {
		return ""
	}
	for i := len(t.Previous) - 1; i >= 0; i-- {
		var last struct{ Question string }
		if json.Unmarshal([]byte(t.Previous[i]), &last) != nil {
			return ""
		}
		q := narrow(last.Question)
		if dateOnlyFollowup(q) {
			continue
		}
		if policyQuestion(q) {
			return q
		}
		break
	}
	return ""
}

func policyLine(label string, span consult.PolicySpan) string {
	day := span.Start
	if span.Start != span.End {
		day += "〜" + span.End
	}
	if span.Pause {
		return label + "の方針は休止（" + day + "）"
	}
	text := span.Text
	if text == "" {
		text = "未設定"
	}
	return label + "の方針「" + text + "」（" + day + "）"
}

func policyStep(t consult.Turn) (string, error) {
	ask := func(msg string) (string, error) { return operation("Answer", msg) }
	query := func(kind, day, category string) (string, error) {
		return operation("Query", consult.Query{Kind: kind, Start: day, End: day, Category: category})
	}
	q := t.Question
	day, kind := t.Start, "policy_period"
	dates := calendar.FindAllString(q, -1)
	rest := calendar.ReplaceAllString(q, "")
	if len(dates) > 1 || len(dates) == 1 && (strings.ContainsAny(rest, "年月") || strings.Contains(rest, "今日") || strings.Contains(rest, "明日") || strings.Contains(rest, "昨日") || strings.Contains(rest, "から") || strings.Contains(rest, "まで") || strings.ContainsAny(rest, "〜～")) {
		return ask("照会したい日を一つ指定してください。月全体なら「今月」か「翌月」と指定してください。")
	}
	if len(dates) == 1 {
		day = consultationDate(t, dates[0])
		kind = "policies"
		q = rest
		if prior := policyFollowup(t); prior != "" {
			q = prior
		}
	} else if strings.Contains(q, "今日") {
		kind = "policies"
	} else if strings.Contains(q, "明日") || strings.Contains(q, "昨日") || strings.Contains(q, "今週") || strings.Contains(q, "来週") {
		return ask("照会したい日を月日で指定してください。")
	}
	next := kind == "policy_period" && (strings.Contains(q, "翌月") || strings.Contains(q, "来月"))
	if kind == "policy_period" && comparePeriods(q) {
		kind = "budget_pair"
	}
	if kind == "policy_period" && (strings.Count(q, "月") > 1 || strings.Contains(q, "再来月") || strings.ContainsAny(q, "年月") && !next && !strings.Contains(q, "今月")) {
		return ask("今月か翌月のどちらかを指定してください。")
	}
	if len(t.History) == 0 {
		return query("budget_refs", day, "")
	}
	var first consult.Selection
	if err := json.Unmarshal([]byte(t.History[0].Result), &first); err != nil {
		return "", err
	}
	category := ""
	for _, b := range first.Refs {
		if strings.Contains(q, b.Category) {
			if category != "" {
				return ask("確認したい費目を一つ指定してください。")
			}
			category = b.Category
		}
	}
	if category == "" {
		return ask("対象日の予算に登録された費目を一つ指定してください。")
	}
	if len(t.History) == 1 {
		return query(kind, day, category)
	}
	var notes []string
	for i, x := range t.History[1:] {
		var s consult.Selection
		if err := json.Unmarshal([]byte(x.Result), &s); err != nil {
			return "", err
		}
		if pair := s.BudgetPair; pair != nil {
			if pair.Missing != "" {
				return ask(pair.Missing + "差額は計算できません。")
			}
			return ask(fmt.Sprintf("%sの予算残は、今月%d円、翌月%d円です。今月の余りは翌月に加えていません。", pair.Category, pair.Current.Remaining, pair.Next.Remaining))
		}
		if len(s.Budgets) != 1 {
			return ask("対象期間の予算を一つに特定できません。期間と費目を確認してください。")
		}
		b := s.Budgets[0]
		label := "今月"
		if i == 1 {
			label = "翌月"
		}
		if kind == "policies" {
			span := consult.PolicySpan{Start: day, End: day, Text: s.Policies[b.ID], Pause: strings.HasSuffix(s.PolicyScopes[b.ID], "は方針を休止")}
			notes = append(notes, policyLine("対象日", span))
		} else {
			for _, span := range s.PolicySpans {
				notes = append(notes, policyLine(label, span))
			}
		}
		if next && i == 0 {
			if b.End >= t.End {
				return ask("翌月は見通しの対象外です。")
			}
			if len(t.History) == 2 {
				end, err := time.Parse(time.DateOnly, b.End)
				if err != nil {
					return "", err
				}
				return query(kind, end.AddDate(0, 0, 1).Format(time.DateOnly), category)
			}
			continue
		}
		msg := fmt.Sprintf("%s〜%s の%sは予算%d円、予算残は%d円です。", b.Start, b.End, category, b.Limit, s.Remaining[b.ID])
		if next {
			msg += "今月の余りは加算していません。"
		}
		return ask(msg + "\n" + strings.Join(notes, "\n"))
	}
	return ask("対象期間の予算を確認できません。")
}
