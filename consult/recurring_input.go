package consult

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type recurringInput struct{ Version, Text string }
type recurringDraft struct {
	Options                        []recurringOption `json:",omitempty"`
	ExistingID, Last               string
	Category, First, Card          string
	Every, MonthsLater, PaymentDay int
	Yen                            int64
	ByMonth                        map[time.Month]int64
	Question                       string
}

const amountPattern = `([1-9][0-9]{0,2}(?:,[0-9]{3})+|[1-9][0-9]{0,8})円`

var recurringLine = regexp.MustCompile(`^は毎月([1-9]|[12][0-9]|3[01])日に?` + amountPattern + `(?:を|の)?(支払い|払う|引き落とし|入金|受け取る)(?:[、。](?:毎年)?([0-9]{1,2}月(?:[と・、][0-9]{1,2}月)*)は` + amountPattern + `(増額|増し|追加)?)?。?$`)
var monthlyPrefix = regexp.MustCompile(`^([^、。\r\n]*?)は[ 　]*毎[ 　]*月`)
var monthlyName = regexp.MustCompile(`^[\p{L}0-9０-９][\p{L}0-9０-９ .・&+　-]{0,39}$`)
var monthlyLetter = regexp.MustCompile(`\p{L}`)
var ambiguousName = regexp.MustCompile(`[+-][0-9]`)

// 「は毎月」の前だけを費目として扱い、名前の空白や数字をそのまま残す。
func monthlyParts(text string) (string, string, bool) {
	line := strings.Trim(text, " 　")
	m := monthlyPrefix.FindStringSubmatchIndex(line)
	if m == nil {
		return "", line, false
	}
	name := strings.TrimRight(line[:m[3]], " 　")
	return name, line[m[3]:], true
}

func validMonthlyName(name string) bool {
	compact := strings.NewReplacer(" ", "", "　", "").Replace(narrowNumbers(name))
	return monthlyName.MatchString(name) && monthlyLetter.MatchString(name) &&
		!strings.Contains(compact, "は") && !strings.Contains(compact, "毎月") &&
		!dateInCategory.MatchString(compact) && !ambiguousName.MatchString(compact) &&
		!unsupportedRecurring.MatchString(strings.NewReplacer("+", "", "-", "").Replace(compact)) &&
		!recurringDirection.MatchString(compact) && !recurringIncrease.MatchString(compact)
}

var splitNumber = regexp.MustCompile(`[0-9][ 　]+[0-9]`)
var dateInCategory = regexp.MustCompile(`[0-9][年月日円]`)
var monthSeparator = regexp.MustCompile(`月[と・、]`)

func recurringAmount(raw string) int64 {
	n, err := strconv.ParseInt(strings.ReplaceAll(raw, ",", ""), 10, 64)
	if err != nil || n > 999999999 {
		return 0
	}
	return n
}

// 説明を編集用の値に変換する。予定IDの発行や保存は行わない。
func (s Snapshot) recurring(q recurringInput) (recurringDraft, error) {
	if q.Version != s.Version {
		return recurringDraft{}, ErrStale
	}
	ask := func(message string) (recurringDraft, error) { return recurringDraft{Question: message}, nil }
	if len(q.Text) > 1024 {
		return recurringDraft{}, ErrLimit
	}
	if serviceEndIntent.MatchString(q.Text) {
		return s.serviceEnd(q.Text), nil
	}
	if strings.Contains(q.Text, "最終入金日") || HasPayLabel(q.Text) && (strings.Contains(q.Text, "から") || employment.MatchString(q.Text)) {
		return s.datedPay(narrowNumbers(q.Text)), nil
	}
	if HasPayLabel(q.Text) {
		return s.monthlyNet(q)
	}
	if x, ok := cycleFields(q.Text); ok {
		return s.cycleDraft(x), nil
	}
	if strings.Contains(q.Text, "翌月") || strings.Contains(q.Text, "カード") {
		return cycleQuestion(), nil
	}
	name, tail, _ := monthlyParts(q.Text)
	line := narrowNumbers(tail)
	if splitNumber.MatchString(line) {
		return ask("日付や金額の数字の間に空白があります。数字を確認してください。")
	}
	line = strings.NewReplacer(" ", "", "　", "").Replace(line)
	if halfYearMention.MatchString(line) {
		return s.seasonalInput(name, line)
	}
	m := recurringLine.FindStringSubmatch(line)
	if m == nil || !validMonthlyName(name) {
		return ask("口座の予定を1件ずつ、費目・毎月の日付・通常額・支払いか入金かの順で入力してください。指定月は「4月と8月は6000円」のように続けます。")
	}
	from, to, e := dates(s.since(), s.End)
	if e != nil {
		return recurringDraft{}, ErrSchedule
	}
	day, _ := strconv.Atoi(m[1])
	first := clamped(month(from), day)
	if first.Before(from) {
		first = clamped(month(from).AddDate(0, 1, 0), day)
	}
	if first.Day() != day {
		return ask("初回の月に指定の日がありません。手入力で初回日を確認してください。")
	}
	if first.After(to) {
		return ask("予測期間内に初回がありません。手入力で開始日を確認してください。")
	}
	sign := int64(-1)
	if m[3] == "入金" || m[3] == "受け取る" {
		sign = 1
	}
	normal := recurringAmount(m[2])
	if normal == 0 {
		return ask("通常額は1円から999,999,999円の範囲で指定してください。")
	}
	d := recurringDraft{Every: 1, Category: name, First: first.Format(time.DateOnly), Yen: sign * normal}
	if m[4] == "" {
		return d, nil
	}
	special := recurringAmount(m[5])
	if special == 0 {
		return ask("指定月の金額を確認してください。")
	}
	if m[6] != "" {
		special += normal
	}
	if special > 999999999 {
		return ask("増額後の金額が入力上限を超えています。")
	}
	d.ByMonth = map[time.Month]int64{}
	for _, raw := range monthSeparator.Split(strings.TrimSuffix(m[4], "月"), -1) {
		n, _ := strconv.Atoi(raw)
		key := time.Month(n)
		if n < 1 || n > 12 || d.ByMonth[key] != 0 {
			return ask("指定月は1月から12月までの範囲で、重複しないように入力してください。")
		}
		d.ByMonth[key] = sign * special
	}
	return d, nil
}

func narrowNumbers(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return '0' + r - '０'
		}
		if r == '，' {
			return ','
		}
		return r
	}, strings.TrimSpace(text))
}
