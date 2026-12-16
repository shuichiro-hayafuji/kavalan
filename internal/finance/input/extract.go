package input

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/pay"
)

type Fields struct{ Action, Category, Direction, Date, OriginalDate, Amount string }
type Group struct {
	Recurring []consult.PayCorrection `json:",omitempty"`
	Line      int
	Choices   []consult.RowReview
	Problem   string
}
type Groups struct {
	application.ForecastWindow
	AsOf   string
	Groups []Group
}

// 金額・日付は原文全体から切り出す。部分一致で桁や月を落とさない。
var paid = regexp.MustCompile(`[+−－-]?[0-9０-９.,，．万千億]+円`)
var number = regexp.MustCompile(`^([0-9]+|[0-9]{1,3}(,[0-9]{3})+)(万)?円$`)
var Calendar = regexp.MustCompile(`(?:[0-9０-９]+年)?[0-9０-９]+月[0-9０-９]+日|(?:[0-9０-９]{4}[-/])?[0-9０-９]+[-/][0-9０-９]+`)
var DateParts = regexp.MustCompile(`^(?:([0-9]{4})[年/-])?([0-9]{1,2})[月/-]([0-9]{1,2})日?$`)

func Narrow(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' || r == '，' {
			return r - '０' + '0'
		}
		return r
	}, s)
}

// 予定とタスクの期限は西暦の指定が必須。
func ReadDate(raw string) (string, error) {
	return FactDate(raw, application.ForecastWindow{})
}

var ExactDate = regexp.MustCompile("^" + DateToken + "$")
var RelativeYear = regexp.MustCompile(`一昨年|再来年|今年|昨年|去年|来年|翌年|前年|本年`)
var incompleteDate = regexp.MustCompile(`[0-9]+(?:年|月|日)|[0-9]+[-/]|[-/][0-9]+`)
var incoming = regexp.MustCompile(`入金|振り込まれ|受け取`)
var paymentDateLabel = regexp.MustCompile(paymentLabel)
var outgoing = regexp.MustCompile(`出金|支払|引き落と|引落|払う`)

func Anchored(line string, f *Fields, window application.ForecastWindow) (application.FactIntent, error) {
	if pay.HasPayLabel(line) {
		return parseNetIncome(line, window)
	}
	bad := application.ErrCandidate
	var v application.FactIntent
	if f == nil || strings.TrimSpace(f.Category) == "" || utf8.RuneCountInString(f.Category) > 48 || !strings.Contains(line, f.Category) || f.Action != "add" && f.Action != "update" {
		return v, bad
	}
	dateLine := line
	if serviceLetter.MatchString(line) {
		if m, ok := serviceParts(line); ok {
			if splitPayDigit.MatchString(Narrow(m[5])) {
				return v, errServiceBoundary
			}
			if parsed, e := parseService(line, window); e == nil {
				if f.Category != parsed.Category || parsed.Update != (f.Action == "update") {
					return v, errServiceBoundary
				}
				dateLine = strings.Replace(line, m[2], "", 1)
			} else if f.Category != m[2] && strings.HasPrefix(m[2], f.Category) && serviceTail.MatchString(strings.TrimPrefix(m[2], f.Category)) {
				return v, errServiceBoundary
			}
		} else if serviceAmount.MatchString(line) || splitPayDigit.MatchString(Narrow(line)) {
			return v, errServiceBoundary
		}
	}
	v.Category = f.Category
	v.Update = f.Action == "update"
	if RelativeYear.MatchString(line) {
		return v, ErrSpecifyYear
	}
	dates := Calendar.FindAllString(dateLine, -1)
	if incompleteDate.MatchString(Narrow(Calendar.ReplaceAllString(dateLine, ""))) {
		return v, ErrSpecifyYear
	}
	var quoted []string
	if f.OriginalDate != "" {
		if !v.Update {
			return v, bad
		}
		quoted = append(quoted, f.OriginalDate)
	}
	if f.Date != "" {
		quoted = append(quoted, f.Date)
	}
	for _, d := range dates {
		if ExactDate.FindString(Narrow(d)) == "" {
			return v, bad
		}
	}
	if !slices.Equal(dates, quoted) {
		return v, bad
	}
	var e error
	if v.Date, e = FactDate(f.Date, window); e != nil {
		return v, e
	}
	if v.OriginalDate, e = FactDate(f.OriginalDate, window); e != nil {
		return v, e
	}
	amounts := paid.FindAllString(line, -1)
	if (f.Amount == "" && len(amounts) > 0) || (f.Amount != "" && !slices.Equal(amounts, []string{f.Amount})) {
		return v, bad
	}
	if f.Amount != "" {
		if (incoming.MatchString(line) && f.Direction != "in") || (outgoing.MatchString(line) && f.Direction != "out") {
			return v, bad
		}
		m := number.FindStringSubmatch(Narrow(f.Amount))
		if m == nil {
			return v, bad
		}
		n, e := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
		if e != nil || n <= 0 || n > 999999999 {
			return v, bad
		}
		if m[3] != "" {
			n *= 10000
		}
		if n > 999999999 {
			return v, bad
		}
		switch f.Direction {
		case "out":
			n = -n
		case "in":
		default:
			return v, bad
		}
		v.Yen = &n
	} else if f.Direction != "" {
		return v, bad
	} else if v.Update && paymentDateLabel.MatchString(strings.Join(strings.Fields(line), "")) {
		v.DebitOnly = true
	}
	if v.Date == "" && v.Yen == nil {
		return v, bad
	}
	return v, nil
}

func CheckedSuggestions(s consult.Snapshot, v application.FactIntent) (consult.Suggested, error) {
	out, e := s.Suggest(v, "")
	if e != nil {
		return consult.Suggested{}, e
	}
	if len(out.Options) > 40 {
		return consult.Suggested{}, application.ErrCandidate
	}
	for _, f := range out.Options {
		if choice, e := s.Suggest(v, f.ID); e == nil {
			out.Rows = append(out.Rows, choice.Rows...)
		} else if v.NextMonthDay != nil {
			return consult.Suggested{}, e
		}
	}
	return out, nil
}

// Batch は抽出器に渡す文字列と、本人が入力した原文の行番号を対応付ける。
type Batch struct {
	lines   []string
	numbers []int
}

func (b Batch) Lines() []string { return slices.Clone(b.lines) }

func Split(textInput string) (Batch, error) {
	if utf8.RuneCountInString(textInput) > 1500 {
		return Batch{}, application.ErrCandidate
	}
	// 空行は抽出に送らず、本人に見せる行番号は貼り付けた文章に合わせる。
	var lines []string
	var numbers []int
	text := strings.ReplaceAll(strings.ReplaceAll(textInput, "\r\n", "\n"), "\r", "\n")
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(lines) >= 10 || utf8.RuneCountInString(line) > 300 {
			return Batch{}, application.ErrCandidate
		}
		lines = append(lines, line)
		numbers = append(numbers, i+1)
	}
	if len(lines) == 0 {
		return Batch{}, application.ErrCandidate
	}

	return Batch{lines, numbers}, nil
}

func (b Batch) Candidates(s consult.Snapshot, items []*Fields) (Groups, error) {
	if len(b.lines) == 0 || items != nil && len(items) != len(b.lines) {
		return Groups{}, application.ErrCandidate
	}
	result := Groups{ForecastWindow: s.Window(), AsOf: s.AsOf}
	for i, line := range b.lines {
		var v application.FactIntent
		var e error
		// 確定は本人が明記した書式に限り、モデルによる追加扱いを防ぐ。
		if items == nil || strings.Contains(line, "確定") || strings.Contains(line, "翌月") {
			v, e = Parse(line, s.Window())
		} else {
			v, e = Anchored(line, items[i], s.Window())
		}
		g := Group{Line: b.numbers[i]}
		if e == nil {
			var options consult.Suggested
			options, e = CheckedSuggestions(s, v)
			g.Choices, g.Recurring = options.Rows, options.Recurring
		}
		if errors.Is(e, errServiceBoundary) || errors.Is(e, domain.ErrFollowingMonth) || errors.Is(e, errNetPay) || errors.Is(e, ErrSpecifyYear) || errors.Is(e, ErrInvalidDate) {
			g.Problem = e.Error()
		} else if len(g.Choices) == 0 {
			g.Problem = "予定を特定できません。費目・日付・入出金の向きを確認してください。"
		}
		result.Groups = append(result.Groups, g)
	}

	return result, nil
}
