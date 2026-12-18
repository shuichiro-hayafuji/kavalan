package input

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/datetext"
)

type TaskQuote struct{ Intent, Title, Due string }

var taskSchedule = regexp.MustCompile(`(?i)予定に|予定を|予定化|カレンダー|outlook|時間を(?:確保|取)|[0-9]+(?:時(?:半|[0-9]+分)?|:[0-9]{2})`)
var taskUnclear = regexp.MustCompile(`今日|明日|明後日|今週|来週|今月|来月|週末|月末|曜日|毎[日週月年]|取り消|取消|[、,].*も追加|しなくて|登録不要|追加不要|しないで|削除|キャンセル|登録しない|変更して|追加しない|[?？]`)
var taskDueMark = regexp.MustCompile(`期限|締切|締め切り|までに`)
var taskSuffix = regexp.MustCompile(`(?i)(?:を)?(?:タスク|to ?do)(?:に|として)?(?:追加|登録|作成)(?:して|する|したい)?(?:ください)?[。！!]?$`)
var taskDateHint = regexp.MustCompile(`[0-9]+(?:年|月|日)|[0-9]+[-/][0-9]+`)

func LocalTask(s string) TaskQuote {
	title := strings.TrimSpace(taskSuffix.ReplaceAllString(s, ""))
	title = strings.TrimSpace(strings.TrimSuffix(title, "期限なし"))
	due := datetext.Calendar.FindString(s)
	if due != "" {
		title = strings.Replace(title, due, "", 1)
		title = taskDueMark.ReplaceAllString(title, "")
	}
	title = strings.TrimSpace(strings.Trim(title, " 、。:："))
	return TaskQuote{"task", title, due}
}

func CheckTask(line string, q TaskQuote) TaskQuote {
	clarify := TaskQuote{Intent: "clarify"}
	text := dayNarrow(line)
	if taskSchedule.MatchString(text) || q.Intent == "schedule" {
		return TaskQuote{Intent: "schedule"}
	}
	if q.Intent != "task" || taskUnclear.MatchString(text) || strings.TrimSpace(q.Title) == "" || strings.TrimSpace(q.Title) != q.Title || utf8.RuneCountInString(q.Title) > 200 || !strings.Contains(line, q.Title) {
		return clarify
	}
	dates := datetext.Calendar.FindAllString(line, -1)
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
	due, ok := datetext.Full(q.Due)
	if !ok {
		return clarify
	}
	q.Due = due
	return q
}
