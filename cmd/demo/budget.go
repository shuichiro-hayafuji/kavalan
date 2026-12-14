package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 模擬応答で解釈できる日付と直前の単一案だけを採用する。
func budgetContext(t consult.Turn) (day, question, prior string, ok bool) {
	q := strings.ReplaceAll(t.Question, ",", "")
	dates := shopDate.FindAllStringSubmatch(q, -1)
	if len(dates) > 1 {
		return
	}
	if len(dates) == 1 {
		month, _ := strconv.Atoi(dates[0][1])
		d, _ := strconv.Atoi(dates[0][2])
		day = fmt.Sprintf("2032-%02d-%02d", month, d)
		if _, e := time.Parse(time.DateOnly, day); e != nil || day < t.Start || day > t.End {
			return
		}
		q = shopDate.ReplaceAllString(q, "")
	} else {
		day = t.Start
		if len(t.Previous) > 0 {
			var prev struct{ Alternatives [][]consult.Difference }
			cleaned := strings.Trim(strings.TrimSpace(q), "。？?")
			cleaned = strings.TrimSuffix(strings.TrimSuffix(cleaned, "なら"), "円")
			if cleaned != "" && amount.FindString(cleaned) == cleaned && json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &prev) == nil && len(prev.Alternatives) == 1 && len(prev.Alternatives[0]) == 1 {
				diff := prev.Alternatives[0][0]
				prior = diff.ID
				day = max(diff.Start, t.Start)
			}
		}
	}
	if strings.Contains(q, "月") || strings.Contains(q, "来期") || strings.Contains(q, "次の期間") {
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
