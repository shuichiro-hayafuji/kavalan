// Package application は相談履歴の範囲とモデル操作の検査を扱う。
package application

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
)

const maxHistory = 8

// Remember は応答が成功してから呼ぶ。最初の希望と直近のやり取りを保持する。
func Remember(previous []string, item string, changed bool) []string {
	if changed {
		return []string{item}
	}
	if len(previous) >= maxHistory {
		previous = append([]string{previous[0]}, previous[len(previous)-(maxHistory-2):]...)
	}
	return append(previous, item)
}

// Allowed は型ごとの入力検査と併用する。同名の操作が繰り返された場合も拒否する。
func Allowed(raw string) bool {
	d := json.NewDecoder(strings.NewReader(raw))
	tok, err := d.Token()
	if err != nil || tok != json.Delim('{') {
		return false
	}
	var op string
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || !domain.Allowed(key) || seen[key] {
			return false
		}
		seen[key] = true
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return false
		}
		if string(value) == "null" {
			continue
		}
		if key == "Answer" {
			var answer string
			if json.Unmarshal(value, &answer) != nil {
				return false
			}
			if strings.TrimSpace(answer) == "" {
				continue
			}
		}
		if op != "" {
			return false
		}
		op = key
	}
	end, err := d.Token()
	return err == nil && end == json.Delim('}') && op != "" && d.Decode(new(any)) == io.EOF
}
