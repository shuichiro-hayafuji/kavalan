package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// ローカルでは照会を1件ずつ要求し、業務側で計算した要約をそのまま表示する。
func simulateDay(t consult.Turn) (string, error) {
	if len(t.DaySkills) == 0 {
		return operation("Answer", "日付をYYYY-MM-DDで1日だけ指定し、食事・体重・予定から確認する項目を教えてください。")
	}
	if len(t.History) < len(t.DaySkills) {
		return operation("DayRead", t.DaySkills[len(t.History)])
	}
	return operation("Answer", "照会しました")
}
