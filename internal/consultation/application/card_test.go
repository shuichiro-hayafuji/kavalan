package application

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCardMinimizes(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"Question": "\n  " + strings.Repeat("文", 44) + "\n", "Answer": "hidden", "Alternatives": []string{"private"}})
	id := strings.Repeat("a", 32)
	now := time.Now()
	card, err := Card(id, "current", 2, now, string(raw))
	if err != nil || card.Title != strings.Repeat("文", 42)+"…" || !card.ExpiresAt.Equal(now) {
		t.Fatal(err, card)
	}
	if _, err := Card("wrong", "current", 1, now, string(raw)); err == nil {
		t.Fatal("id")
	}
	if _, err := Card(id, "current", 1, now, "unreadable"); err == nil {
		t.Fatal("history")
	}
}
