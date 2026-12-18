package input

import "testing"

func TestLocalTaskIntent(t *testing.T) {
	for _, v := range []struct{ line, intent, title, due string }{
		{"開発タスク", "task", "開発タスク", ""},
		{"読書 期限12032-03-19", "clarify", "", ""},
		{"牛乳を買う", "task", "牛乳を買う", ""},
		{"資料整理をタスクに追加して", "task", "資料整理", ""},
		{"読書 期限なし", "task", "読書", ""},
		{"資料整理 期限2032年3月18日", "task", "資料整理", "2032-03-18"},
		{"散歩 期限２０３２年２月２９日", "task", "散歩", "2032-02-29"},
		{"資料整理を予定に入れて", "schedule", "", ""},
		{"10:30から読書", "schedule", "", ""},
		{"散歩 期限2031年2月29日", "clarify", "", ""},
		{"明日までに読書", "clarify", "", ""},
		{"読書 期限3月18日", "clarify", "", ""},
		{"読書を登録しないで", "clarify", "", ""},
		{"読書 期限2032年3月18日か2032年3月19日", "clarify", "", ""},
	} {
		got := CheckTask(v.line, LocalTask(v.line))
		if got != (TaskQuote{v.intent, v.title, v.due}) {
			t.Errorf("%s: %+v", v.line, got)
		}
	}
}
