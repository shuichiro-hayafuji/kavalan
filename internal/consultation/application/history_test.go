package application

import (
	"strings"
	"testing"
)

func TestRestoreSummaryOnly(t *testing.T) {
	raw := []string{`{"Question":"fixture","Answer":"ok","LocalHold":true,"Daily":{"Amount":99},"Card":{"ID":"private"},"Alternatives":[[{"ID":"private"}]]}`}
	saved, ok := SaveHistory(raw)
	if !ok || len(saved) != 1 || strings.Contains(saved[0], "private") || strings.Contains(saved[0], "Daily") || !strings.Contains(saved[0], "LocalHold") {
		t.Fatal(saved)
	}
	clean, ok := RestoreHistory(saved)
	if !ok || clean[0] != saved[0] {
		t.Fatal(clean)
	}
	for _, item := range []string{"null", "[]", raw[0], `{"Alternatives":[[]]}`, `{"Card":{}}`, `{"Daily":{}}`} {
		if _, ok := RestoreHistory([]string{item}); ok {
			t.Fatal(item)
		}
	}
}
