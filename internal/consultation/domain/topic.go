// Package domain は相談の範囲と権限を扱う。
package domain

import "strings"

// 文頭に独立した切り替え宣言がある場合だけ、新しい相談として扱う。
func SplitTopic(question string) (string, bool) {
	text := strings.TrimSpace(question)
	marker, rest := text, ""
	if i := strings.IndexAny(text, "。、：:\r\n"); i >= 0 {
		marker = strings.TrimSpace(text[:i])
		rest = strings.TrimSpace(strings.TrimLeft(text[i:], "。、：:\r\n"))
	}
	switch marker {
	case "別の相談", "別の相談です", "新しい相談", "新しい相談です", "別件", "別件です", "別の話題", "別の話題です", "話題を変えます", "別の相談をしたい":
		if rest != "" {
			return rest, true
		}
		return question, true
	default:
		return question, false
	}
}
