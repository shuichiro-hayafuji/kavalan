package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

var spendingQuestion = regexp.MustCompile(`^(?:(今月と翌月|今期と次期|今月|今期)|(` + calendar.String() + `)から(` + calendar.String() + `)まで)の(?:(.+?)の)?(購入実績とカード引落|カード利用と引落|購入実績と資金移動|支払方法別の購入実績|チャージとATM出金を含む購入実績)(?:を比較|を比べて|を教えて|は)?[？?。]?$`)

func spendingStep(t consult.Turn, m []string) (string, error) {
	category := m[4]
	if category == "全費目" {
		category = ""
	}
	kind := "spending"
	if m[5] != "購入実績とカード引落" && m[5] != "カード利用と引落" {
		kind = "payment_mix"
	}
	query := consult.Query{Kind: kind + "_period", Start: t.Start, End: t.Start, Category: category}
	if m[2] != "" {
		query.Kind = kind
		query.Start, query.End = consultationDate(t, m[2]), consultationDate(t, m[3])
		if query.Start == "" || query.End == "" || query.Start > query.End {
			return operation("Answer", "対象期間の開始日と終了日を確認してください。")
		}
	}
	both := m[1] == "今月と翌月" || m[1] == "今期と次期"
	if both && kind == "payment_mix" {
		query.Kind = "payment_mix_pair"
	}
	if len(t.History) == 0 {
		return operation("Query", query)
	}
	var lines string
	for _, step := range t.History {
		var result consult.Selection
		if err := json.Unmarshal([]byte(step.Result), &result); err != nil {
			return "", err
		}
		if both && len(t.History) == 1 {
			if query.Kind == "payment_mix_pair" {
				if len(result.Spending) < 2 {
					lines = "翌期は見通しの対象外です。"
				}
			} else if result.End < t.End {
				end, e := time.Parse(time.DateOnly, result.End)
				if e != nil {
					return "", e
				}
				query.Start = end.AddDate(0, 0, 1).Format(time.DateOnly)
				query.End = query.Start
				return operation("Query", query)
			} else {
				lines = "翌期は見通しの対象外です。"
			}
		}
		for _, row := range result.Spending {
			if row.Mix != nil && row.Mix.Budget != nil {
				b := row.Mix.Budget
				lines += fmt.Sprintf("%sの予算%d円から使用済みの%d円を引くと残りは%d円です。", row.Category, b.Limit, b.Spent, b.Remaining)
			}
			if row.Count == 0 && row.DueCount == 0 && (row.Mix == nil || row.Mix.Transfers == nil) {
				lines += row.Start + "〜" + row.End + "の該当記録はありません。"
				continue
			}
			lines += fmt.Sprintf("%s〜%sの購入実績は%d円（カード利用%d円）、登録した購入に対応するカード引落は%d円（うち見込み%d円）です。", row.Start, row.End, row.Purchases, row.Used, row.Due, row.EstimatedDue)
			if mix := row.Mix; mix != nil {
				lines += fmt.Sprintf("購入実績のうち即時払いは%d円、チャージ残高の利用は%d円、ATMで引き出した現金の利用は%d円です。", mix.Debit, mix.Charge, mix.ATM)
				if mix.Prior > 0 {
					lines += fmt.Sprintf("このうち%d円は期間前に口座から移した分で、再度の出金はありません。", mix.Prior)
				}
				if v := mix.Transfers; v != nil {
					if v.Later > 0 {
						lines += fmt.Sprintf("この期間に口座から移したうち%d円は照会範囲内の後の期間に使っています。", v.Later)
					}
					lines += fmt.Sprintf("対応する期間内の資金移動%d円は購入実績に足していません。", v.Charge+v.ATM)
					if v.Charge > 0 {
						lines += fmt.Sprintf("チャージのうち照会範囲内の購入は%d円、差額は%d円です。", v.ChargeAssigned, v.ChargeUnmatched)
					}
					if v.ATM > 0 {
						lines += fmt.Sprintf("ATM出金のうち照会範囲内の購入は%d円、差額は%d円です。", v.ATMAssigned, v.ATMUnmatched)
					}
					lines += "差額には範囲外の利用もあり得るため、手元の残高は分かりません。"
				}
			}
		}
	}
	return operation("Answer", lines+"引落は購入実績に加算していません。")
}
