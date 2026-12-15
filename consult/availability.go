package consult

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const availabilityDate = `(?:[0-9]{4}年)?[0-9]{1,2}月[0-9]{1,2}日|(?:[0-9]{4}[-/])?[0-9]{1,2}[-/][0-9]{1,2}`

var availabilityQuestion = regexp.MustCompile(`^(この案|その案|変更案|[0-9]+案目)?(?:だと|で|なら)?[、 ]*(見込み入金を(?:すべて)?除いて[、 ]*)?(?:副業の最短入金日(?:は|を|が)|副業の入金(?:は|が)最短で?) *(` + availabilityDate + `)(?:に変更|にして|から|なら|だと|の場合|にすると)?(?:、?いくら必要)?$`)
var availabilityFollow = regexp.MustCompile(`^(?:では|じゃあ)?[、 ]*(` + availabilityDate + `)(?:なら|だと|に変更|にして)?$`)

// 年を省いた入力は見通しの中に候補が一つだけある場合に限る。
func (s Snapshot) availableDay(raw string) string {
	parts := strings.Split(strings.NewReplacer("年", "-", "月", "-", "日", "", "/", "-").Replace(raw), "-")
	if len(parts) != 2 && len(parts) != 3 {
		return ""
	}
	month, _ := strconv.Atoi(parts[len(parts)-2])
	day, _ := strconv.Atoi(parts[len(parts)-1])
	a, b, e := dates(s.since(), s.End)
	if e != nil {
		return ""
	}
	found := ""
	for y := a.Year(); y <= b.Year(); y++ {
		d := time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if d.Year() != y || int(d.Month()) != month || d.Day() != day || d.Before(a) || d.After(b) {
			continue
		}
		if len(parts) == 3 && parts[0] != d.Format("2006") {
			continue
		}
		if found != "" {
			return ""
		}
		found = d.Format(time.DateOnly)
	}
	return found
}

func availabilitySummary(plan FundingPlan, day string) string {
	text := fmt.Sprintf("最短入金日を%sとすると、前日までに別途%d円、当日以降に追加で%d円が必要です。", day, plan.BeforeAvailable, plan.Total-plan.BeforeAvailable)
	for _, due := range plan.Deadlines {
		if due.Date >= day {
			return text + fmt.Sprintf("当日以降の最初の期限は%sで、必要な手取りは%d円です。", due.Date, due.Additional)
		}
	}
	return text
}
