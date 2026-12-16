package consult

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// カード名は照合のキーになるため、入力どおりの表記を使う。
type cycleQuotes struct {
	Category, First, Every, Normal, Card, Payment string
}

const cycleName = `([\p{Han}\p{Hiragana}\p{Katakana}ーa-zA-ZＡ-Ｚａ-ｚ0-9・]{1,40})`
const cycleDate = `([0-9]{4}年[0-9]{1,2}月[0-9]{1,2}日|[0-9]{4}-[0-9]{2}-[0-9]{2})`
const cycleEvery = `(毎月|[1-9][0-9]{0,2}[ヶカかケ]月(?:ごと|毎))`
const cyclePay = `[、。](?:引落日(?:は)?|引き落とし日は)?(翌月[0-9]{1,2}日)(?:に)?(?:引落し?|引き落とし|引き落とされます|です)?。?$`

var cardCycle = regexp.MustCompile("^" + cycleName + "は" + cycleDate + "から" + cycleEvery + "に?" + amountPattern + "を" + cycleName + "で(?:購入|支払い)(?:します)?" + cyclePay)
var cardCycleAlt = regexp.MustCompile("^" + cycleDate + "から" + cycleEvery + "に?" + cycleName + "を" + cycleName + "で" + amountPattern + "(?:で)?(?:購入|支払い)(?:します)?" + cyclePay)
var cycleNumber = regexp.MustCompile(`^[0-9]+`)
var uncertainCycle = regexp.MustCompile(`不明|未定|未確認|不要|停止|解約|変更|取消|中止|以外|または|もしくは|キャンセル|口座|現金|振込|未指定|なし|[0-9][年月日円]`)

// 定期購入の費目だけを先に取り出す。カード名は請求照合に使うため従来の制約を保つ。
var cycleCategory = regexp.MustCompile(`^[ 　]*([^は、。\r\n]+?)は`)
var cycleAltCategory = regexp.MustCompile(`^[0-9０-９年月日 　-]+から[ 　]*(?:毎月|[0-9０-９]+[ヶカかケ]月(?:ごと|毎))[ 　]*に?[ 　]*([^を、。\r\n]+?)を`)

func cycleFields(text string) (cycleQuotes, bool) {
	if !strings.Contains(text, "翌月") {
		return cycleQuotes{}, false
	}
	for _, pattern := range []*regexp.Regexp{cycleCategory, cycleAltCategory} {
		pos := pattern.FindStringSubmatchIndex(text)
		if pos == nil {
			continue
		}
		name := strings.Trim(text[pos[2]:pos[3]], " 　")
		if !validMonthlyName(name) || uncertainCycle.MatchString(strings.NewReplacer(" ", "", "　", "").Replace(narrowNumbers(name))) {
			continue
		}
		fields, ok := parseCycle(text[:pos[2]] + "費目" + text[pos[3]:])
		if ok && fields.Category == "費目" {
			fields.Category = name
			return fields, true
		}
	}
	// 既存の書式で区切りに空白を含む場合も、費目の検証は省略しない。
	fields, ok := parseCycle(text)
	if !ok || !validMonthlyName(fields.Category) {
		return cycleQuotes{}, false
	}
	return fields, true
}

func parseCycle(text string) (cycleQuotes, bool) {
	line := narrowNumbers(text)
	if splitNumber.MatchString(line) || strings.ContainsAny(line, "\r\n") {
		return cycleQuotes{}, false
	}
	line = strings.NewReplacer(" ", "", "　", "").Replace(line)
	if m := cardCycle.FindStringSubmatch(line); m != nil {
		if !strings.Contains(text, m[1]) || !strings.Contains(text, m[5]) {
			return cycleQuotes{}, false
		}
		return cycleQuotes{m[1], m[2], m[3], m[4] + "円", m[5], m[6]}, true
	}
	if m := cardCycleAlt.FindStringSubmatch(line); m != nil {
		if !strings.Contains(text, m[3]) || !strings.Contains(text, m[4]) {
			return cycleQuotes{}, false
		}
		return cycleQuotes{m[3], m[1], m[2], m[5] + "円", m[4], m[6]}, true
	}
	return cycleQuotes{}, false
}

func cycleQuestion() recurringDraft {
	return recurringDraft{Question: "費目、初回購入日（年を含む）、購入周期、1回分の金額、カード名、翌月の引落日を確認してください。"}
}

func (s Snapshot) cycleDraft(x cycleQuotes) recurringDraft {
	if uncertainCycle.MatchString(x.Category) || uncertainCycle.MatchString(x.Card) || x.Card == "カード" || x.Card == "クレジットカード" || strings.ContainsAny(x.Card, "はを") || strings.Contains(x.Category, "は") {
		return cycleQuestion()
	}
	layout := time.DateOnly
	if strings.Contains(x.First, "年") {
		layout = "2006年1月2日"
	}
	first, err := time.Parse(layout, x.First)
	every := 1
	if x.Every != "毎月" {
		every, _ = strconv.Atoi(cycleNumber.FindString(x.Every))
	}
	day, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(x.Payment, "翌月"), "日"))
	amount := recurringAmount(strings.TrimSuffix(x.Normal, "円"))
	if err != nil || day < 1 || day > 31 || every < 1 || every > 120 || amount == 0 {
		return cycleQuestion()
	}
	pay := clamped(month(first).AddDate(0, 1, 0), day)
	if first.Format(time.DateOnly) > s.End || pay.Year() > 9999 || pay.Format(time.DateOnly) < s.since() {
		return recurringDraft{Question: "初回の引落が予測開始日以降になるように、予測期間の末日までの初回購入日を確認してください。"}
	}
	return recurringDraft{Category: x.Category, First: first.Format(time.DateOnly), Every: every, Card: x.Card, MonthsLater: 1, PaymentDay: day, Yen: -amount}
}
