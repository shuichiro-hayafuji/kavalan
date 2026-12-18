package datetext

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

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

// Full は年を補わず、実在する日付だけを返す。
func Full(raw string) (string, bool) {
	parts := DateParts.FindStringSubmatch(Narrow(raw))
	if parts == nil || parts[1] == "" || parts[1] == "0000" {
		return "", false
	}
	month, _ := strconv.Atoi(parts[2])
	day, _ := strconv.Atoi(parts[3])
	date := fmt.Sprintf("%s-%02d-%02d", parts[1], month, day)
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return "", false
	}
	return date, true
}
