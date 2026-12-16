package application

import "testing"

func TestExplicitRead(t *testing.T) {
	for _, q := range []string{"体重", "2032-02-30の食事", "2032-02-13から2032-02-14の体重", "2032-02-13の体重以外", "2032-02-13の予定を登録", "2032-02-13の食事は見ないで"} {
		if len(DaySkills(q)) != 0 {
			t.Fatal(q)
		}
	}
	if s := DaySkills("2032-02-29の予定と体重を教えて"); len(s) != 2 || s[0].Kind != "体重" || s[1].Kind != "予定" {
		t.Fatal(s)
	}
}

func TestWeekSkill(t *testing.T) {
	for _, q := range []string{"今週の体重の内訳", "2032-02-30の週の家計の内訳", "2032-02-13の週の体重以外を教えて", "2032-02-13の週の振り返りを保存", "2032-02-13の週の予定と体重の内訳"} {
		if _, _, ok := WeekSkill(q); ok {
			t.Fatal(q)
		}
	}
	for q, want := range map[string]string{"振り返り": "", "食事の内訳": "meals", "家計の根拠を教えて": "budget", "体重の内訳": "weight", "予定を教えて": "plans"} {
		if skill, d, ok := WeekSkill("2032-02-29の週の" + q); !ok || skill.Date != "2032-02-29" || d != want {
			t.Fatal(q, d)
		}
	}
}
