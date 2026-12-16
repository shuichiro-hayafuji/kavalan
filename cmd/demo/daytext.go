package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

type dayQuote struct {
	Title, Duration, Due string
	Priority             dayplan.Priority
}
type dayQuotes struct {
	Free       []string
	Activities []dayQuote
}
type daySuggestion struct {
	Free       []dayplan.Slot
	Activities []dayplan.Activity
}

const hourExpr = `([0-9]{1,2})(?::([0-9]{2})|時(?:([0-9]{1,2})分|半)?)`

var interval = regexp.MustCompile("^" + hourExpr + ` *(?:-|〜|～|から) *` + hourExpr + "$")
var duration = regexp.MustCompile(`^(?:([0-9]{1,2})時間)?(?:([0-9]{1,3})分)?$`)
var activityLine = regexp.MustCompile(`^(.+?)(?: +([0-9０-９]+時間(?:[0-9０-９]+分)?|[0-9０-９]+分))?(?: +(中|低))?$`)

func dayNarrow(v string) string {
	return strings.NewReplacer("：", ":", "　", " ", "半", "30分").Replace(narrow(v))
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

func localDay(lines []string) dayQuotes {
	var q dayQuotes
	for _, line := range lines {
		if _, ok := parseWindow(line); ok {
			q.Free = append(q.Free, line)
			continue
		}
		if strings.ContainsAny(line, ":：〜～") || strings.Contains(strings.ReplaceAll(line, "時間", ""), "時") {
			return dayQuotes{}
		}
		m := activityLine.FindStringSubmatch(strings.ReplaceAll(line, "　", " "))
		if m == nil {
			return dayQuotes{}
		}
		a := dayQuote{Title: strings.TrimSpace(m[1]), Duration: m[2], Priority: dayplan.Medium}
		if m[3] == "低" {
			a.Priority = dayplan.Low
		}
		q.Activities = append(q.Activities, a)
	}
	return q
}

func validateDay(lines []string, q dayQuotes) (daySuggestion, bool) {
	var out daySuggestion
	if len(q.Activities)+len(q.Free) == 0 || len(q.Free) > 12 || len(q.Activities) > 20 {
		return out, false
	}
	quoted := func(s string) bool {
		for _, line := range lines {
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
		}
		return false
	}
	for _, raw := range q.Free {
		s, ok := parseWindow(raw)
		if !ok || !quoted(raw) {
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
		if v.Priority != dayplan.Low && v.Priority != dayplan.Medium || strings.TrimSpace(v.Title) == "" || utf8.RuneCountInString(v.Title) > 100 || seen[v.Title] || !quoted(v.Title) || !quoted(v.Duration) || !quoted(v.Due) {
			return out, false
		}
		seen[v.Title] = true
		a := dayplan.Activity{Title: v.Title, Priority: v.Priority}
		if v.Duration != "" {
			m := duration.FindStringSubmatch(narrow(v.Duration))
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
			parts := dateParts.FindStringSubmatch(narrow(v.Due))
			if parts == nil || parts[1] == "" || parts[1] == "0000" {
				return out, false
			}
			due, e := readDate(v.Due)
			if e != nil {
				return out, false
			}
			a.Due = due
		}
		out.Activities = append(out.Activities, a)
	}
	return out, true
}

func dayText(extract extractFunc) http.HandlerFunc {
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
		lines := strings.Split(strings.TrimSpace(body.Text), "\n")
		if len(lines) > 24 || utf8.RuneCountInString(body.Text) > 1500 {
			w.WriteHeader(422)
			return
		}
		for i, line := range lines {
			lines[i] = strings.TrimSpace(line)
			if lines[i] == "" || utf8.RuneCountInString(lines[i]) > 400 {
				w.WriteHeader(422)
				return
			}
		}
		var q dayQuotes
		if extract == nil {
			q = localDay(lines)
		} else {
			if !readModelFields(w, r, extract, lines, &q) {
				return
			}
		}
		v, ok := validateDay(lines, q)
		if !ok {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
}

func readModelFields(w http.ResponseWriter, r *http.Request, extract extractFunc, lines []string, dst any) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	raw, e := extract(ctx, lines)
	switch {
	case errors.Is(e, consult.ErrUnauthorized):
		w.WriteHeader(401)
		return false
	case errors.Is(e, consult.ErrQuota):
		w.WriteHeader(429)
		return false
	case e != nil || ctx.Err() != nil:
		w.WriteHeader(502)
		return false
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 32768 || decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(502)
		return false
	}
	return true
}
