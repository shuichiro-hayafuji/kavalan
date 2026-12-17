package application

import "slices"

type Scope uint8

const (
	Denied Scope = iota
	Finance
	Daily
	Weekly
)

// QuestionScope は質問から許可範囲を再構成する。項目の欠落を家計相談として扱わない。
func QuestionScope(question string, offered []Skill) Scope {
	if week, _, ok := WeekSkill(question); ok {
		if len(offered) == 1 && offered[0] == week {
			return Weekly
		}
		return Denied
	}
	expected := DaySkills(question)
	if !slices.Equal(expected, offered) {
		return Denied
	}
	if len(expected) > 0 {
		return Daily
	}
	return Finance
}
