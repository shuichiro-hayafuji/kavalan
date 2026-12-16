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
