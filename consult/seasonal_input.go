package consult

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type recurringOption struct{ Label, Text string }

var halfYearMention = regexp.MustCompile(`半年|[6６六][かカケヶ箇]月`)
var halfYearSuffix = regexp.MustCompile(`^(?:([0-9]{1,2})月(?:から|を起点に))?(?:半年|6[かカケヶ箇]月)(?:ごと|毎|に(?:1|一)(?:回|度))(?:に|は|、)?(総額|合計|追加で|差額)?` + amountPattern + `(に増額|になる|増額|追加|増し)?。?$`)

// 増額の起点月と総額・加算額を入力文から確定できない場合は、書き換え候補だけを返す。
func (s Snapshot) seasonalInput(name, line string) (recurringDraft, error) {
	ask := func(msg string) (recurringDraft, error) { return recurringDraft{Question: msg}, nil }
	split := strings.IndexAny(line, "、。")
	if split < 0 || !validMonthlyName(name) {
		return ask("毎月の費目・日付・通常額・入出金の向きに続けて、増額月と金額を入力してください。")
	}
	base := name + line[:split]
	normal, e := s.recurring(recurringInput{s.Version, base})
	if e != nil || normal.Question != "" {
		return normal, e
	}
	suffix := strings.TrimPrefix(line[split+len("、"):], "毎年")
	m := halfYearSuffix.FindStringSubmatch(suffix)
	if m == nil || len(normal.ByMonth) > 0 {
		return ask("増額の起点月と金額を「7月から半年ごとに総額3000円」のように入力してください。")
	}
	start, _ := strconv.Atoi(m[1])
	if m[1] != "" && (start < 1 || start > 12) {
		return ask("増額の起点月は1月から12月で指定してください。")
	}
	n := recurringAmount(m[3])
	if n == 0 {
		return ask("増額月の金額を確認してください。")
	}
	total := m[2] == "総額" || m[2] == "合計" || m[4] == "に増額" || m[4] == "になる"
	add := m[2] == "追加で" || m[2] == "差額" || m[4] == "増額" || m[4] == "追加" || m[4] == "増し"
	if total && add {
		return ask("増額月の総額と通常月に加える金額が混在しています。どちらか一方で指定してください。")
	}
	regular := normal.Yen
	if regular < 0 {
		regular = -regular
	}
	if add && n > 999999999-regular {
		return ask("増額後の金額が入力上限を超えています。")
	}
	if total && n <= regular {
		return ask("増額月の総額は通常月より大きい金額で指定してください。")
	}
	if start == 0 {
		r := recurringDraft{Question: "増額する月を選んでください。毎年この2か月に適用します。"}
		for i := 1; i <= 6; i++ {
			r.Options = append(r.Options, recurringOption{fmt.Sprintf("%d月と%d月", i, i+6), fmt.Sprintf("%s、%d月から%s", base, i, suffix)})
		}
		return r, nil
	}
	if !total && !add {
		r := recurringDraft{Question: "指定した金額は増額月の総額ですか、それとも通常月に加える金額ですか？"}
		if n > regular {
			r.Options = append(r.Options, recurringOption{fmt.Sprintf("総額%d円", n), fmt.Sprintf("%s、%d月から半年ごとに総額%d円", base, start, n)})
		}
		if n <= 999999999-regular {
			r.Options = append(r.Options, recurringOption{fmt.Sprintf("%d円を加算（総額%d円）", n, regular+n), fmt.Sprintf("%s、%d月から半年ごとに%d円追加", base, start, n)})
		}
		if len(r.Options) == 0 {
			return ask("増額後の金額を確認してください。")
		}
		return r, nil
	}
	if add {
		n += regular
	}
	if normal.Yen < 0 {
		n = -n
	}
	month := time.Month((start-1)%6 + 1)
	normal.ByMonth = map[time.Month]int64{month: n, month + 6: n}
	return normal, nil
}
