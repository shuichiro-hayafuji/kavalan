package application

import (
	"encoding/json"
	"strings"
)

const DailyTitle = "日別記録の照会"

// 採用できる差分と一時的なカード・日額の候補は保存対象から外す。
// 旧版と同じ JSON 表現で、復元時は保存対象外の値があれば拒否する。
type historySummary struct {
	LocalHold        bool            `json:",omitempty"`
	LocalAllocation  bool            `json:",omitempty"`
	Card             json.RawMessage `json:",omitempty"`
	Daily            json.RawMessage `json:",omitempty"`
	Question, Answer string
	Alternatives     []json.RawMessage
}

func SaveHistory(items []string) ([]string, bool)    { return summaries(items, false) }
func RestoreHistory(items []string) ([]string, bool) { return summaries(items, true) }

func summaries(items []string, restoring bool) ([]string, bool) {
	if len(items) == 0 || len(items) > maxHistory {
		return nil, false
	}
	result := make([]string, 0, len(items))
	for _, raw := range items {
		var item historySummary
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &item) != nil {
			return nil, false
		}
		if restoring && (len(item.Alternatives) > 0 || present(item.Card) || present(item.Daily)) {
			return nil, false
		}
		// 旧版では照会前に回答すると、日別の質問と回答が原文で残った。
		if len(DaySkills(item.Question)) > 0 {
			item = historySummary{Question: DailyTitle, Answer: "アプリ内で確認"}
		}
		item.Card, item.Daily, item.Alternatives = nil, nil, nil
		data, err := json.Marshal(item)
		if err != nil {
			return nil, false
		}
		result = append(result, string(data))
	}
	return result, true
}
func present(v json.RawMessage) bool { return len(v) > 0 && string(v) != "null" }
