package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestBalanceExpenseSteps(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "id", Category: "private", Date: "2032-02-15", Yen: yen(-123456), Confidence: "unknown"})
	orig := clone(s)
	const first = `{"Query":{"Kind":"period_ends","Start":"2032-02-13","End":"2032-02-16"}}`
	const early = `{"BalanceExpenses":{"Version":"v1","Through":"2032-02-14"}}`
	const second = `{"Query":{"Kind":"period_cash","Start":"2032-02-15","End":"2032-02-15"}}`
	const late = `{"BalanceExpenses":{"Version":"v1","Through":"2032-02-15"}}`
	const answer = `{"Answer":"確定額は777円です。"}`
	run := func(ops ...string) (Reply, error) {
		t.Helper()
		thread := new(Thread)
		return thread.Discuss(t.Context(), s, 0, "期限別に比較して", func(_ context.Context, turn Turn) (string, error) {
			n := len(turn.History)
			if n >= len(ops) {
				t.Fatal("余計な照会", n)
			}
			if n > 0 && strings.Contains(turn.History[n-1].Request, "BalanceExpenses") {
				x := turn.History[n-1]
				var summary balanceExpenseSummary
				if err := json.Unmarshal([]byte(x.Result), &summary); err != nil || x.BudgetGapCounts == nil || x.BudgetGapCounts.Current != len(s.budgetGapsThrough(summary.Through)) {
					t.Fatal(x)
				}
				for _, word := range []string{"private", "PendingAmount", "Periods", "Deadlines", "Category", "Sources", "Closing"} {
					if strings.Contains(x.Result, word) {
						t.Fatal(word, x.Result)
					}
				}
			}
			return ops[n], nil
		})
	}
	r, err := run(first, early, second, late, answer)
	if err != nil || len(r.Sources) != 4 || len(r.Funding) != 2 || len(r.FactWindows) != 2 || len(r.Proposals) != 0 || r.Funding[0].PendingCount != 0 || r.Funding[1].PendingCount != 1 || !strings.Contains(r.Text, "試算を比較") || strings.Contains(r.Text, "777") || !reflect.DeepEqual(s, orig) {
		t.Fatal(err, r.Text)
	}
	for _, check := range r.BudgetChecks {
		for _, gap := range check.Gaps {
			if gap.End > "2032-02-15" {
				t.Fatal(gap)
			}
		}
	}
	for _, ops := range [][]string{
		{early}, {first, late}, {first, early, early},
		{first, early, `{"Preview":{"Version":"v1","Changes":[]}}`},
		{first, early, `{"Query":{"Kind":"facts","Start":"2032-02-13","End":"2032-02-14"}}`},
		{first, strings.Replace(early, "v1", "v1\",\"Category\":\"private", 1)},
		{first, strings.Replace(early, "2032-02-14", "", 1)},
		{`{"Query":{"Kind":"month_ends","Start":"2032-02-13","End":"2032-02-16"}}`, early},
		{`{"Query":{"Kind":"budgets","Start":"2032-02-13","End":"2032-02-14"}}`, first, early},
	} {
		if _, err := run(ops...); !errors.Is(err, ErrStep) {
			t.Fatal(ops, err)
		}
	}
	if _, err := run(first, strings.Replace(early, "v1", "old", 1)); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}
