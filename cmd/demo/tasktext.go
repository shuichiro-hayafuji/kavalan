package main

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

type taskQuote struct{ Intent, Title, Due string }

var taskSchedule = regexp.MustCompile(`(?i)予定に|予定を|予定化|カレンダー|outlook|時間を(?:確保|取)|[0-9]+(?:時(?:半|[0-9]+分)?|:[0-9]{2})`)
var taskUnclear = regexp.MustCompile(`今日|明日|明後日|今週|来週|今月|来月|週末|月末|曜日|毎[日週月年]|取り消|取消|[、,].*も追加|しなくて|登録不要|追加不要|しないで|削除|キャンセル|登録しない|変更して|追加しない|[?？]`)
var taskDueMark = regexp.MustCompile(`期限|締切|締め切り|までに`)
var taskSuffix = regexp.MustCompile(`(?i)(?:を)?(?:タスク|to ?do)(?:に|として)?(?:追加|登録|作成)(?:して|する|したい)?(?:ください)?[。！!]?$`)
var taskDateHint = regexp.MustCompile(`[0-9]+(?:年|月|日)|[0-9]+[-/][0-9]+`)

func localTask(s string) taskQuote {
	title := strings.TrimSpace(taskSuffix.ReplaceAllString(s, ""))
	title = strings.TrimSpace(strings.TrimSuffix(title, "期限なし"))
	due := calendar.FindString(s)
	if due != "" {
		title = strings.Replace(title, due, "", 1)
		title = taskDueMark.ReplaceAllString(title, "")
	}
	title = strings.TrimSpace(strings.Trim(title, " 、。:："))
	return taskQuote{"task", title, due}
}

func checkTask(line string, q taskQuote) taskQuote {
	clarify := taskQuote{Intent: "clarify"}
	text := dayNarrow(line)
	if taskSchedule.MatchString(text) || q.Intent == "schedule" {
		return taskQuote{Intent: "schedule"}
	}
	if q.Intent != "task" || taskUnclear.MatchString(text) || strings.TrimSpace(q.Title) == "" || strings.TrimSpace(q.Title) != q.Title || utf8.RuneCountInString(q.Title) > 200 || !strings.Contains(line, q.Title) {
		return clarify
	}
	dates := calendar.FindAllString(line, -1)
	if len(dates) == 0 {
		if q.Due != "" || taskDateHint.MatchString(text) || taskDueMark.MatchString(strings.ReplaceAll(text, "期限なし", "")) {
			return clarify
		}
		return q
	}
	if len(dates) != 1 || taskDateHint.MatchString(strings.Replace(text, dayNarrow(q.Due), "", 1)) || dates[0] != q.Due || !taskDueMark.MatchString(text) || strings.Contains(text, "期限なし") || strings.Contains(q.Title, q.Due) {
		return clarify
	}
	prefix, _, _ := strings.Cut(text, dayNarrow(q.Due))
	if len(prefix) > 0 && prefix[len(prefix)-1] >= '0' && prefix[len(prefix)-1] <= '9' {
		return clarify
	}
	parts := dateParts.FindStringSubmatch(narrow(q.Due))
	if parts == nil || parts[1] == "" || parts[1] == "0000" {
		return clarify
	}
	due, err := readDate(q.Due)
	if err != nil {
		return clarify
	}
	q.Due = due
	return q
}

func taskText(extract extractFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var body struct{ Text string }
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		line := strings.TrimSpace(body.Text)
		if line == "" || strings.ContainsAny(line, "\r\n\x00") || utf8.RuneCountInString(line) > 400 {
			w.WriteHeader(422)
			return
		}
		var q taskQuote
		if extract == nil {
			q = localTask(line)
		} else if !readModelFields(w, r, extract, []string{line}, &q) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(checkTask(line, q))
	}
}
