package application

import (
	"regexp"
	"strings"
	"time"
)

// Skill は相談文で指定された日と照会先だけをモデルに提示する。
type Skill struct{ Kind, Date string }

// 模擬推論では対象日と項目を特定できる質問だけを扱う。否定や除外を含む曖昧な指定では開示しない。
var explicitRead = regexp.MustCompile(`^(?:日別確認[ ：:]*)?([0-9]{4}-[0-9]{2}-[0-9]{2})[ の]*((?:食事|体重|予定)(?:[ と、・,]+(?:食事|体重|予定))*)(?:の記録)?(?:を(?:教えて|確認したい|見せて)|は)?[。?？]*$`)

func DaySkills(text string) []Skill {
	m := explicitRead.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return nil
	}
	date := m[1]
	if _, err := time.Parse(time.DateOnly, date); err != nil || date < "0002-01-01" || date > "9998-12-31" {
		return nil
	}
	var skills []Skill
	for _, kind := range []string{"食事", "体重", "予定"} {
		if strings.Contains(m[2], kind) {
			skills = append(skills, Skill{kind, date})
		}
	}
	return skills
}
