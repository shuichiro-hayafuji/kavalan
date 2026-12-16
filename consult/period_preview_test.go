package consult

import (
	"strings"
	"testing"
)

func TestPeriodPolicy(t *testing.T) {
	s := fixture()
	const policy = `{"Query":{"Kind":"policies","Category":"food","Start":"2032-02-13","End":"2032-02-13"}}`
	const op = `{"PeriodPreview":{"Version":"v1","BudgetID":"f","Unit":"remaining","Yen":12}}`
	for _, steps := range [][]string{
		{op}, {policy, strings.Replace(op, "v1", "stale", 1)}, {policy, strings.Replace(op, "12", "null", 1)}, {policy, strings.Replace(op, "12", "-1", 1)}, {policy, strings.Replace(op, "remaining", "daily", 1)},
		{policy, strings.Replace(op, `"Yen"`, `"OffsetBudgetID":"s","Yen"`, 1)},
		{strings.ReplaceAll(policy, "02-13", "02-14"), op}, {strings.Replace(policy, "policies", "budgets", 1), op},
	} {
		if _, e := s.Discuss(t.Context(), "試算", cardSteps(t, steps...)); e == nil {
			t.Fatal(steps)
		}
	}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "総額", cardSteps(t, policy, strings.Replace(strings.Replace(op, "remaining", "total", 1), "12", "3", 1)))
	if e != nil || len(r.Proposals) > 0 || !strings.Contains(r.Text, "すでに5円") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 1, "12円", nil)
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].After != 12 {
		t.Fatal(e, r.Text)
	}
}
