package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

type extractFunc func(context.Context, []string) (string, error)
type fields struct{ Action, Category, Direction, Date, OriginalDate, Amount string }
type group struct {
	Recurring []consult.PayCorrection `json:",omitempty"`
	Line      int
	Choices   []consult.RowReview
	Problem   string
}
type groups struct {
	consult.ForecastWindow
	AsOf   string
	Groups []group
}

// 金額・日付は原文全体から切り出す。部分一致で桁や月を落とさない。
var paid = regexp.MustCompile(`[+−－-]?[0-9０-９.,，．万千億]+円`)
var number = regexp.MustCompile(`^([0-9]+|[0-9]{1,3}(,[0-9]{3})+)(万)?円$`)
var calendar = regexp.MustCompile(`(?:[0-9０-９]+年)?[0-9０-９]+月[0-9０-９]+日|(?:[0-9０-９]{4}[-/])?[0-9０-９]+[-/][0-9０-９]+`)
var dateParts = regexp.MustCompile(`^(?:([0-9]{4})[年/-])?([0-9]{1,2})[月/-]([0-9]{1,2})日?$`)

func narrow(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' || r == '，' {
			return r - '０' + '0'
		}
		return r
	}, s)
}

// 予定とタスクの期限は西暦の指定が必須。
func readDate(raw string) (string, error) {
	return factDate(raw, consult.ForecastWindow{})
}

var exactDate = regexp.MustCompile("^" + dateToken + "$")
var relativeYear = regexp.MustCompile(`一昨年|再来年|今年|昨年|去年|来年|翌年|前年|本年`)
var incompleteDate = regexp.MustCompile(`[0-9]+(?:年|月|日)|[0-9]+[-/]|[-/][0-9]+`)
var incoming = regexp.MustCompile(`入金|振り込まれ|受け取`)
var paymentDateLabel = regexp.MustCompile(paymentLabel)
var outgoing = regexp.MustCompile(`出金|支払|引き落と|引落|払う`)

func anchored(line string, f *fields, window consult.ForecastWindow) (consult.FactIntent, error) {
	if consult.HasPayLabel(line) {
		return parseNetIncome(line, window)
	}
	bad := consult.ErrCandidate
	var v consult.FactIntent
	if f == nil || strings.TrimSpace(f.Category) == "" || utf8.RuneCountInString(f.Category) > 48 || !strings.Contains(line, f.Category) || f.Action != "add" && f.Action != "update" {
		return v, bad
	}
	dateLine := line
	if serviceLetter.MatchString(line) {
		if m, ok := serviceParts(line); ok {
			if splitPayDigit.MatchString(narrow(m[5])) {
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
		} else if serviceAmount.MatchString(line) || splitPayDigit.MatchString(narrow(line)) {
			return v, errServiceBoundary
		}
	}
	v.Category = f.Category
	v.Update = f.Action == "update"
	if relativeYear.MatchString(line) {
		return v, errSpecifyYear
	}
	dates := calendar.FindAllString(dateLine, -1)
	if incompleteDate.MatchString(narrow(calendar.ReplaceAllString(dateLine, ""))) {
		return v, errSpecifyYear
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
		if exactDate.FindString(narrow(d)) == "" {
			return v, bad
		}
	}
	if !slices.Equal(dates, quoted) {
		return v, bad
	}
	var e error
	if v.Date, e = factDate(f.Date, window); e != nil {
		return v, e
	}
	if v.OriginalDate, e = factDate(f.OriginalDate, window); e != nil {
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
		m := number.FindStringSubmatch(narrow(f.Amount))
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

func checkedSuggestions(s consult.Snapshot, v consult.FactIntent) (consult.Suggested, error) {
	out, e := s.Suggest(v, "")
	if e != nil {
		return consult.Suggested{}, e
	}
	if len(out.Options) > 40 {
		return consult.Suggested{}, consult.ErrCandidate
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

func extractHandler(b *consult.Book, extract extractFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var body struct{ Text string }
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		if utf8.RuneCountInString(body.Text) > 1500 {
			w.WriteHeader(422)
			return
		}
		// 空行は抽出に送らず、本人に見せる行番号は貼り付けた文章に合わせる。
		var lines []string
		var numbers []int
		text := strings.ReplaceAll(strings.ReplaceAll(body.Text, "\r\n", "\n"), "\r", "\n")
		for i, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if len(lines) >= 10 || utf8.RuneCountInString(line) > 300 {
				w.WriteHeader(422)
				return
			}
			lines = append(lines, line)
			numbers = append(numbers, i+1)
		}
		if len(lines) == 0 {
			w.WriteHeader(422)
			return
		}
		s := b.Snapshot()
		result := groups{ForecastWindow: s.Window(), AsOf: s.AsOf}
		var items []*fields
		if extract != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
			defer cancel()
			raw, e := extract(ctx, lines)
			switch {
			case errors.Is(e, consult.ErrUnauthorized):
				w.WriteHeader(401)
				return
			case errors.Is(e, consult.ErrQuota):
				w.WriteHeader(429)
				return
			case e != nil || ctx.Err() != nil:
				w.WriteHeader(502)
				return
			}
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if len(raw) > 32768 || decoder.Decode(&items) != nil || decoder.Decode(new(any)) != io.EOF || len(items) != len(lines) {
				w.WriteHeader(502)
				return
			}
		}
		for i, line := range lines {
			var v consult.FactIntent
			var e error
			// 確定は本人が明記した書式に限り、モデルによる追加扱いを防ぐ。
			if extract == nil || strings.Contains(line, "確定") || strings.Contains(line, "翌月") {
				v, e = parse(line, s.Window())
			} else {
				v, e = anchored(line, items[i], s.Window())
			}
			g := group{Line: numbers[i]}
			if e == nil {
				var options consult.Suggested
				options, e = checkedSuggestions(s, v)
				g.Choices, g.Recurring = options.Rows, options.Recurring
			}
			if errors.Is(e, errServiceBoundary) || errors.Is(e, consult.ErrFollowingMonth) || errors.Is(e, errNetPay) || errors.Is(e, errSpecifyYear) || errors.Is(e, errInvalidDate) {
				g.Problem = e.Error()
			} else if len(g.Choices) == 0 {
				g.Problem = "予定を特定できません。費目・日付・入出金の向きを確認してください。"
			}
			result.Groups = append(result.Groups, g)
		}
		if b.Snapshot().Version != s.Version {
			w.WriteHeader(409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}
