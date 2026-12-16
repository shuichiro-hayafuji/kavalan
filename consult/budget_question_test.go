package consult

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRestoreBudgetQuestion(t *testing.T) {
	s := Snapshot{Version: "sample", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 400}
	rows := []NewBudgetRow{
		{Category: "食費", Start: s.Start, Mode: "rate", Yen: yen(10)},
		{Category: "日用品", Start: s.Start, Mode: "dated", Payment: s.Start, Yen: yen(50)},
	}
	q := &budgetQuestion{Rows: rows, Amount: 30, KeepFood: true}
	wait, err := q.restore(s)
	if err != nil || !wait.keepFood || len(wait.rows) != 2 || *wait.amount != 30 {
		t.Fatal(err)
	}
	for _, day := range []string{"2032-04-14", "2032-05-15", "4月20日", "invalid"} {
		invalid := *q
		invalid.Funding = &budgetFunding{AvailableFrom: day}
		if _, err := invalid.restore(s); err != ErrRecovery {
			t.Fatal(day, err)
		}
	}
	if pendingBudget(wait, &fundingSelection{exclude: true, waitingDate: true}) != nil {
		t.Fatal("partial conditions")
	}
	raw, err := json.Marshal(pendingBudget(wait, nil))
	if err != nil || strings.Contains(string(raw), "Alternatives") || strings.Contains(string(raw), "After") {
		t.Fatal("stored adoption")
	}
	th := Thread{newWait: wait}
	r, e := th.Discuss(t.Context(), s, 0, "食費です", nil)
	if e != nil || !strings.Contains(r.Text, "維持") || len(r.Proposals) != 0 {
		t.Fatal(e, r.Text)
	}
	th = Thread{newWait: wait}
	r, e = th.Discuss(t.Context(), s, 0, "別の相談です。日用品です", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.Previous) > 0 {
			t.Fatal("previous trial shared")
		}
		return `{"Answer":"別件です"}`, nil
	})
	if e != nil || len(r.Proposals) != 0 || th.newWait != nil {
		t.Fatal("leaked budget", e)
	}
	for _, bad := range []budgetQuestion{{Rows: rows, Amount: -1}, {Rows: rows, Amount: 1000000000}, {Rows: nil}, {Rows: append(rows, rows[0])}} {
		if _, err := bad.restore(s); err != ErrRecovery {
			t.Fatal("invalid question", err)
		}
	}
}
