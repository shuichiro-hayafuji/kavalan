package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var shopAmount = regexp.MustCompile(`[0-9]+円`)
var shopDate = regexp.MustCompile(`([0-9]{1,2})月([0-9]{1,2})日`)

func followup(q string) bool {
	switch strings.Trim(strings.TrimSpace(q), "。？?") {
	case "今回だけ例外", "今回だけ例外にして", "今回だけ例外にしたい":
		return true
	}
	return false
}
func shoppingQuestion(q string) bool {
	return strings.Contains(q, "買") || strings.Contains(q, "使って") || strings.Contains(q, "使える")
}

// 画面検証用の限定的な言い回し。モデル接続時にも金額はアプリが試算する。
func shoppingStep(t consult.Turn) (string, error) {
	q := strings.ReplaceAll(t.Question, ",", "")
	answer := func(text string) (string, error) { return operation("Answer", text) }
	if len(t.History) == 0 {
		return operation("Query", consult.Query{Kind: "budgets", Start: t.Start, End: t.End})
	}
	if len(t.History) == 1 {
		var data consult.Selection
		if e := json.Unmarshal([]byte(t.History[0].Result), &data); e != nil {
			return "", e
		}
		amounts := shopAmount.FindAllString(q, -1)
		if len(amounts) != 1 || strings.ContainsAny(q, "万千百億兆.-−") {
			return answer("購入額を円単位の数字で1つ書いてください。")
		}
		n, e := strconv.ParseInt(strings.TrimSuffix(amounts[0], "円"), 10, 64)
		if e != nil || n <= 0 || n > 9999999 {
			return answer("購入額を確認してください。")
		}
		dates := shopDate.FindAllStringSubmatch(q, -1)
		if len(dates) > 2 || len(amount.FindAllString(shopDate.ReplaceAllString(q, ""), -1)) != 1 {
			return answer("利用日、購入額、カードなら引落日の順に書いてください。")
		}
		use, pay := t.Start, t.Start
		card := strings.Contains(q, "カード") || strings.Contains(q, "引落") || strings.Contains(q, "引き落")
		if card && len(dates) != 2 || !card && len(dates) > 1 {
			return answer("カード払いなら利用日と引落日を指定してください。例「3月20日に食費で1200円買う。カード引落は4月10日」")
		}
		for i, m := range dates {
			month, _ := strconv.Atoi(m[1])
			day, _ := strconv.Atoi(m[2])
			value := fmt.Sprintf("2032-%02d-%02d", month, day)
			if _, e := time.Parse(time.DateOnly, value); e != nil || value < t.Start || value > t.End || i > 0 && value < use {
				return answer("デモの対象期間内で、利用日以降に支払う日付を指定してください。")
			}
			if i == 0 {
				use = value
			}
			pay = value
		}
		var target string
		for _, b := range data.Budgets {
			if b.Start <= use && use <= b.End && strings.Contains(q, b.Category) {
				if target != "" {
					return answer("費目を1つに絞ってください。")
				}
				target = b.ID
			}
		}
		if target == "" {
			return answer("食費・日用品・交際費のどれから使いますか？ 購入額も一緒に書いてください。")
		}
		return operation("Shopping", consult.Shopping{Version: t.Version, BudgetID: target, Amount: n, Use: use, Payment: pay})
	}
	var a consult.Advice
	if e := json.Unmarshal([]byte(t.History[1].Result), &a); e != nil {
		return "", e
	}
	response := "予算の範囲内です。"
	if a.After < 0 {
		response = "予算を超えるため、金額を見直してください。"
	}
	if a.Policy != "" {
		if strings.HasPrefix(q, "今回だけ例外。") || strings.HasPrefix(q, "今回だけ例外で、") || strings.HasSuffix(q, "今回だけ例外") {
			response = "今回だけ方針を適用せずに試算しました。" + response
		} else if avoid(a.Policy, q) {
			response = "今期の方針に沿って、今回は見送りをおすすめします。" + response
		} else {
			response += "今期の方針も確認してください。"
		}
	}
	if a.PaymentBalance < 0 {
		response += "支払日に残高が不足します。"
	} else if a.FirstGap != "" {
		response += "購入日以降に残高が不足する日があります。"
	}
	if a.DebitFirstGap > 0 {
		response += "当日の出金が入金より先だと一時的に不足します。"
	}
	if a.Later != nil && a.Later.Policy == "" {
		response += "給与入金後の試算も確認してください。"
	}
	return answer(response)
}

func avoid(policy, q string) bool {
	for _, phrase := range []string{"は控える", "を控える", "は見送る", "は買わない"} {
		if subject, _, ok := strings.Cut(policy, phrase); ok && strings.TrimSpace(subject) != "" && strings.Contains(q, strings.TrimSpace(subject)) {
			return true
		}
	}
	return false
}
