package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func isEvidenceQuestion(q string) bool {
	return strings.Contains(q, "照合") || strings.Contains(q, "二重計上")
}

// 模擬応答は指定した日・期間と費目だけを照会する。
var evidencePattern = regexp.MustCompile(`^([0-9]{1,2})月([0-9]{1,2})日(?:から([0-9]{1,2})月([0-9]{1,2})日まで)?の(.+?)(?:の照合結果|は二重計上|を照合|の二重計上)(?:を確認|を見せて|して|されている|は)?[？?。]?$`)

func evidenceStep(t consult.Turn) (string, error) {
	ask := func() (string, error) {
		return operation("Answer", "日付と費目を指定してください。例「4月15日から4月16日までの給与の照合結果は？」。全費目を調べる場合は「入出金」と指定できます。")
	}
	if len(t.History) == 0 {
		m := evidencePattern.FindStringSubmatch(strings.TrimSpace(t.Question))
		if m == nil {
			return ask()
		}
		day := func(m, d string) string {
			v, e := time.Parse("2006-1-2", "2032-"+m+"-"+d)
			if e != nil {
				return ""
			}
			return v.Format(time.DateOnly)
		}
		start := day(m[1], m[2])
		end := start
		if m[3] != "" {
			end = day(m[3], m[4])
		}
		if start < t.Start || end > t.End || start > end {
			return ask()
		}
		category := strings.TrimSpace(m[5])
		if category == "" || shopDate.MatchString(category) || strings.Contains(category, "から") {
			return ask()
		}
		if category == "入出金" || category == "全費目" {
			category = ""
		}
		return operation("Query", consult.Query{Kind: "facts", Start: start, End: end, Category: category})
	}
	var r consult.Selection
	if e := json.Unmarshal([]byte(t.History[0].Result), &r); e != nil {
		return "", e
	}
	if len(r.Facts) == 0 {
		return operation("Answer", "指定した条件の入出金は見つかりませんでした。費目名と期間を確認してください。")
	}
	msg := fmt.Sprintf("照会した%d件のうち、残高計算に使うのは%d件です。", len(r.Facts), len(r.Facts)-len(r.Excluded))
	if len(r.Links) == 0 {
		msg += "照合済みの組はありません。未照合の重複は判断できません。"
	} else {
		msg += fmt.Sprintf("照合済みの%d組は予定を重ねて計上しません。", len(r.Links))
		for _, l := range r.Links {
			if l.CSV == "" || l.Scheduled == "" {
				msg += "照会範囲外の取引があります。"
				break
			}
		}
	}
	return operation("Answer", msg+"「照会と試算」から内訳を確認できます。")
}
