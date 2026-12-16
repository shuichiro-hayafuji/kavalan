package application

import (
	"strings"
	"time"
)

// Skill は相談文で指定された日と照会先だけをモデルに提示する。
type Skill struct{ Kind, Date string }

// 模擬推論では対象日と項目を特定できる質問だけを扱う。否定や除外を含む曖昧な指定では開示しない。
func DaySkills(text string) []Skill {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, "日別確認"); ok {
		text = strings.TrimLeft(rest, " ：:")
	}
	if len(text) <= len(time.DateOnly) {
		return nil
	}
	date := text[:len(time.DateOnly)]
	if _, err := time.Parse(time.DateOnly, date); err != nil || date < "0002-01-01" || date > "9998-12-31" {
		return nil
	}
	fields := strings.TrimLeft(text[len(date):], " の")
	fields = strings.TrimRight(fields, "。?？")
	for _, suffix := range []string{"を教えて", "を確認したい", "を見せて", "は"} {
		if rest, ok := strings.CutSuffix(fields, suffix); ok {
			fields = rest
			break
		}
	}
	fields = strings.TrimSuffix(fields, "の記録")
	selected := map[string]bool{}
	for _, name := range strings.FieldsFunc(fields, func(r rune) bool { return strings.ContainsRune(" と、・,", r) }) {
		switch name {
		case "食事", "体重", "予定":
			selected[name] = true
		default:
			return nil
		}
	}
	var skills []Skill
	for _, kind := range []string{"食事", "体重", "予定"} {
		if selected[kind] {
			skills = append(skills, Skill{kind, date})
		}
	}
	return skills
}
