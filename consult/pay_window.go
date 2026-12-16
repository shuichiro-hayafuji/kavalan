package consult

import (
	"regexp"
	"strings"
	"time"
)

var payPeriod = regexp.MustCompile("^" + cycleName + "は" + cycleDate + "から(?:" + cycleDate + "まで)?毎月(.+)$")
var finalPay = regexp.MustCompile("^" + cycleName + "は" + cycleDate + "が最終入金日(?:です)?。?$")
var employment = regexp.MustCompile("勤務|入社|退職|在籍|就業|契約期間|締め|最終入金日|カード")

func payDate(value string) (time.Time, error) {
	if strings.Contains(value, "年") {
		return time.Parse("2006年1月2日", value)
	}
	return time.Parse(time.DateOnly, value)
}

func (s Snapshot) datedPay(line string) recurringDraft {
	ask := recurringDraft{Question: "勤務期間と入金日を区別するため、初回と最終の入金日を年から指定してください。終了が未定なら初回だけ指定できます。"}
	if splitNumber.MatchString(line) || strings.ContainsAny(line, "\r\n") {
		return ask
	}
	line = strings.NewReplacer(" ", "", "　", "").Replace(line)
	validName := func(name string) bool {
		return !strings.Contains(name, "は") && !uncertainCycle.MatchString(name) && !employment.MatchString(name) && !HasPayLabel(name)
	}
	if m := finalPay.FindStringSubmatch(line); m != nil && validName(m[1]) {
		last, err := payDate(m[2])
		if err != nil {
			return ask
		}
		return s.endPay(m[1], last.Format(time.DateOnly))
	}
	m := payPeriod.FindStringSubmatch(line)
	if m == nil || !validName(m[1]) {
		return ask
	}
	first, err := payDate(m[2])
	start := first.Format(time.DateOnly)
	if err != nil || start < s.since() || start > s.End {
		return recurringDraft{Question: "初回の入金日を予測期間内で指定してください。"}
	}
	amount, ok := NetPayAmount(m[4])
	if !ok {
		return recurringDraft{Question: PayQuestion}
	}
	d := recurringDraft{Category: m[1], First: start, Every: 1, Yen: amount}
	if m[3] != "" {
		last, err := payDate(m[3])
		if err != nil || last.Before(first) || !clamped(month(last), first.Day()).Equal(last) {
			return recurringDraft{Question: "最終入金日は初回以降の同じ日付です。その日がない月は月末を指定してください。"}
		}
		d.Last = last.Format(time.DateOnly)
	}
	return d
}

func (s Snapshot) endPay(category, date string) recurringDraft {
	ask := recurringDraft{Question: "最終入金日に一致する終了日未設定の月次入金を1件に絞れません。継続予定から対象と個別の変更を確認してください。"}
	if date < s.since() || date > s.End {
		return ask
	}
	var found *Series
	for i := range s.Schedule.Rules {
		r := &s.Schedule.Rules[i]
		if r.Category != category || r.Every != 1 || r.Yen <= 0 || r.Card != "" || r.Last != "" || r.First > date {
			continue
		}
		if found != nil {
			return ask
		}
		found = r
	}
	if found == nil {
		return ask
	}
	// 延期した入金や後続の例外を、終了日の変更で黙って消さない。
	for key, change := range found.Exceptions {
		if key > date[:7] || change.Payment > date {
			return recurringDraft{Question: "最終入金日より後に個別の変更があります。継続予定で変更内容を確認してください。"}
		}
	}
	t, _ := time.Parse(time.DateOnly, date)
	lines, err := found.Expand(t, t)
	if err != nil || len(lines) != 1 || lines[0].Payment != date || lines[0].Use != date || lines[0].Yen <= 0 {
		return ask
	}
	return recurringDraft{ExistingID: found.ID, Category: category, Every: 1, First: found.First, Last: date, Yen: found.Yen, ByMonth: found.ByMonth}
}
