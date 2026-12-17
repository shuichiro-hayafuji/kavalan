package dayplan

type Kind string

const (
	Event Kind = "event"
	Task  Kind = "task"
)

// Targets には現在の接続で使用できる送信先だけを設定する。
type Targets struct{ Calendar, ToDo string }

type DeliveryTarget struct {
	Kind         Kind
	ID           string
	RemovalLists []string
}

func (t Targets) Matches(b DeliveryTarget) bool {
	switch b.Kind {
	case Event:
		if t.Calendar == "" || t.Calendar != b.ID {
			return false
		}
	case Task:
		if t.ToDo == "" || t.ToDo != b.ID || len(b.RemovalLists) != 0 {
			return false
		}
	default:
		return false
	}
	for _, id := range b.RemovalLists {
		if t.ToDo == "" || id != t.ToDo {
			return false
		}
	}
	return true
}

// MatchesDay は予定と任意のタスク追加を、先頭の操作を実行する前にまとめて確認する。
func (t Targets) MatchesDay(b []DeliveryTarget) bool {
	if len(b) < 1 || len(b) > 2 || b[0].Kind != Event || !t.Matches(b[0]) {
		return false
	}
	return len(b) == 1 || b[1].Kind == Task && t.Matches(b[1])
}
