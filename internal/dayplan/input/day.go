package input

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/datetext"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

type DayQuote struct {
	Title, Duration, Due string
	Priority             dayplan.Priority
}
type DayQuotes struct {
	Free       []string
	Activities []DayQuote
}
type DaySuggestion struct {
	Free       []dayplan.Slot
	Activities []dayplan.Activity
}

const hourExpr = `([0-9]{1,2})(?::([0-9]{2})|時(?:([0-9]{1,2})分|半)?)`

var interval = regexp.MustCompile("^" + hourExpr + ` *(?:-|〜|～|から) *` + hourExpr + "$")
var duration = regexp.MustCompile(`^(?:([0-9]{1,2})時間)?(?:([0-9]{1,3})分)?$`)
var activityLine = regexp.MustCompile(`^(.+?)(?: +([0-9０-９]+時間(?:[0-9０-９]+分)?|[0-9０-９]+分))?(?: +(中|低))?$`)

func dayNarrow(v string) string {
	return strings.NewReplacer("：", ":", "　", " ", "半", "30分").Replace(datetext.Narrow(v))
}

func parseWindow(raw string) (dayplan.Slot, bool) {
	m := interval.FindStringSubmatch(dayNarrow(raw))
	if m == nil {
		return dayplan.Slot{}, false
	}
	clock := func(i int) int {
		h, _ := strconv.Atoi(m[i])
		n, _ := strconv.Atoi(m[i+1] + m[i+2])
		if n >= 60 || h >= 24 {
			return -1
		}
		return h*60 + n
	}
	s := dayplan.Slot{Start: clock(1), End: clock(4)}
	return s, s.Start >= 0 && s.Start < s.End
}

func LocalDay(lines []string) DayQuotes {
	var q DayQuotes
	for _, line := range lines {
		if _, ok := parseWindow(line); ok {
			q.Free = append(q.Free, line)
			continue
		}
		if strings.ContainsAny(line, ":：〜～") || strings.Contains(strings.ReplaceAll(line, "時間", ""), "時") {
			return DayQuotes{}
		}
		m := activityLine.FindStringSubmatch(strings.ReplaceAll(line, "　", " "))
		if m == nil {
			return DayQuotes{}
		}
		a := DayQuote{Title: strings.TrimSpace(m[1]), Duration: m[2], Priority: dayplan.Medium}
		if m[3] == "低" {
			a.Priority = dayplan.Low
		}
		q.Activities = append(q.Activities, a)
	}
	return q
}

func ValidateDay(lines []string, q DayQuotes) (DaySuggestion, bool) {
	var out DaySuggestion
	if len(q.Activities)+len(q.Free) == 0 || len(q.Free) > 12 || len(q.Activities) > 20 {
		return out, false
	}
	quoted := func(line, s string) bool {
		if s == "" {
			return true
		}
		for offset := 0; offset < len(line); {
			i := strings.Index(line[offset:], s)
			if i < 0 {
				break
			}
			i += offset
			end := i + len(s)
			isDigit := func(r rune) bool { return r >= '0' && r <= '9' || r >= '０' && r <= '９' }
			before, _ := utf8.DecodeLastRuneInString(line[:i])
			after, _ := utf8.DecodeRuneInString(line[end:])
			first, _ := utf8.DecodeRuneInString(s)
			last, _ := utf8.DecodeLastRuneInString(s)
			if !(isDigit(first) && isDigit(before) || isDigit(last) && isDigit(after)) {
				return true
			}
			offset = end
		}
		return false
	}
	together := func(title, duration, due string) bool {
		for _, line := range lines {
			if quoted(line, title) && quoted(line, duration) && quoted(line, due) {
				return true
			}
		}
		return false
	}
	for _, raw := range q.Free {
		s, ok := parseWindow(raw)
		if !ok || !together(raw, "", "") {
			return out, false
		}
		out.Free = append(out.Free, s)
	}
	sort.Slice(out.Free, func(i, j int) bool { return out.Free[i].Start < out.Free[j].Start })
	for i, s := range out.Free {
		if i > 0 && out.Free[i-1].End > s.Start {
			return out, false
		}
	}
	seen := map[string]bool{}
	for _, v := range q.Activities {
		if v.Priority != dayplan.Low && v.Priority != dayplan.Medium || strings.TrimSpace(v.Title) == "" || utf8.RuneCountInString(v.Title) > 100 || seen[v.Title] || !together(v.Title, v.Duration, v.Due) {
			return out, false
		}
		seen[v.Title] = true
		a := dayplan.Activity{Title: v.Title, Priority: v.Priority}
		if v.Duration != "" {
			m := duration.FindStringSubmatch(datetext.Narrow(v.Duration))
			if m == nil {
				return out, false
			}
			h, _ := strconv.Atoi(m[1])
			n, _ := strconv.Atoi(m[2])
			a.Minutes = h*60 + n
			if a.Minutes < 1 || a.Minutes > 1440 || m[1] != "" && n >= 60 {
				return out, false
			}
		}
		if v.Due != "" {
			due, ok := datetext.Full(v.Due)
			if !ok {
				return out, false
			}
			a.Due = due
		}
		out.Activities = append(out.Activities, a)
	}
	return out, true
}
