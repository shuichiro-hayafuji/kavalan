package consult

import (
	"bytes"
	"encoding/json"
	"testing"
)

func legacyDayDigest(d DayChange) string { raw, _ := json.Marshal(d); return sum(raw) }

func TestDayDigestParity(t *testing.T) {
	original := receiptImage(t)
	text := "週のメモ"
	inputs := []DayChange{{}, {Date: "2032-02-14"}, {OperationID: "other"}, {Revision: 3}, {Grams: 50100}, {OriginalDate: "2032-02-15"}, {Goal: &HealthGoal{Mode: "maintain"}}, {Reflection: &text}}
	type pair struct{ old, current string }
	var cases []pair
	for _, d := range inputs {
		for _, photo := range [][]byte{nil, {}, original, bytes.Clone(original), original[1:]} {
			d.Photo = photo
			before := legacyDayDigest(d)
			current, id := d.replayDigest()
			if photo != nil && id != sum(photo) || photo == nil && id != "" || before != legacyDayDigest(d) {
				t.Fatal("image changed")
			}
			cases = append(cases, pair{before, current})
		}
	}
	for i, a := range cases {
		for j, b := range cases {
			if (a.old == b.old) != (a.current == b.current) {
				t.Fatal(i, j)
			}
		}
	}
}

func BenchmarkDayDigest(b *testing.B) {
	d := DayChange{Photo: make([]byte, 6<<20)}
	for _, tc := range []struct {
		name   string
		digest func(DayChange) string
	}{
		{"original", legacyDayDigest},
		{"hash", func(d DayChange) string { v, _ := d.replayDigest(); return v }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tc.digest(d)
			}
		})
	}
}
