package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestReadbackWeek(t *testing.T) {
	now := time.Date(2032, 1, 10, 0, 0, 0, 0, time.UTC)
	history := func(delay time.Duration) string {
		var log strings.Builder
		for day := 8; day >= 0; day-- {
			at := now.Add(-time.Duration(day) * 24 * time.Hour)
			done := at
			if day == 4 {
				done = at.Add(delay)
			}
			fmt.Fprintln(&log, at.Format(time.RFC3339Nano), done.Format(time.RFC3339Nano))
		}
		return log.String()
	}
	var out bytes.Buffer
	good := history(0)
	if e := inspectReceipts(strings.NewReader(good+good), &out, now); e != nil || !strings.Contains(out.String(), "照合後の空白=0s") {
		t.Fatal(e, out.String())
	}
	out.Reset()
	if e := inspectReceipts(strings.NewReader(history(time.Minute)), &out, now); e == nil || !strings.Contains(out.String(), "照合後の空白=1m0s") {
		t.Fatal(e, out.String())
	}
	for _, suffix := range []string{"\n", "x", "2032-01-02T00:00:00Z 2032-01-01T00:00:00Z\n", "2032-01-02T00:00:00Z 2033-01-02T00:00:00Z\n", strings.Repeat("x", 5000)} {
		out.Reset()
		if e := inspectReceipts(strings.NewReader(good+suffix), &out, now); e == nil || out.Len() != 0 {
			t.Fatal("invalid input")
		}
	}
}
