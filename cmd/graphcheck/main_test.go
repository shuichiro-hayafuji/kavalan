package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func TestReadOnlyReport(t *testing.T) {
	var out bytes.Buffer
	r := msgraph.Check{
		Calendar: msgraph.Destination{Kind: msgraph.Event, ID: "private-id", Read: msgraph.Ready, Eligibility: msgraph.Ready},
		ToDo:     msgraph.Destination{Kind: msgraph.Task, ID: "private-list", Read: msgraph.Ready, Eligibility: msgraph.Ready},
	}
	if report(&out, r) != 0 || strings.Contains(out.String(), "private") || strings.Count(out.String(), "unchecked") != 4 {
		t.Fatal("unexpected report")
	}
	r.ToDo.Eligibility = msgraph.Missing
	out.Reset()
	if report(&out, r) != 1 || !strings.Contains(out.String(), "missing") {
		t.Fatal("missing list")
	}
}
