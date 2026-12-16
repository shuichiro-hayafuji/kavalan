package input_test

import (
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
)

func TestBatchEvidence(t *testing.T) {
	s := consult.Snapshot{Start: "2032-02-15", End: "2032-03-14", Anchor: 15, Version: "fixture"}
	batch, err := input.Split("\r\n2月18日に交通費を700円支払い\r\n\r\n 2月20日に給与を額面800円入金")
	if err != nil {
		t.Fatal(err)
	}
	lines := batch.Lines()
	lines[0] = "2月18日に交通費を100円支払い"
	local, err := s.Candidates(batch, nil)
	if err != nil || len(local.Groups) != 2 || local.Groups[0].Line != 2 || len(local.Groups[0].Choices) != 1 || local.Groups[1].Line != 4 || len(local.Groups[1].Choices) != 0 || local.Groups[1].Problem == "" {
		t.Fatal(local, err)
	}
	if _, err = s.Candidates(batch, []*input.Fields{nil}); err == nil {
		t.Fatal("missing line")
	}
	altered, err := s.Candidates(batch, []*input.Fields{{Action: "add", Category: "交通費", Date: "2月18日", Direction: "out", Amount: "100円"}, nil})
	if err != nil || len(altered.Groups[0].Choices) != 0 {
		t.Fatal("unquoted amount")
	}
	for _, raw := range []string{"\n", strings.Repeat("あ", 301), strings.Repeat("一\n", 11), strings.Repeat(" ", 1500) + "一"} {
		if _, err := input.Split(raw); err == nil {
			t.Fatal("invalid batch")
		}
	}
}
