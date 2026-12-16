package domain

import "testing"

func TestApplyRevisions(t *testing.T) {
	b := []Budget{{ID: "a", Limit: 8, Spent: 5}, {ID: "b", Limit: 9, Spent: 3}}
	for _, bad := range []BudgetRevision{{"b", 9, 2}, {"b", 8, 3}, {"c", 9, 3}, {"a", 5, 6}} {
		if ApplyRevisions(b, []BudgetRevision{{"a", 8, 5}, bad}) || b[0].Limit != 8 || b[1].Limit != 9 {
			t.Fatal("partial update", bad)
		}
	}
	if !ApplyRevisions(b, []BudgetRevision{{"b", 9, 3}, {"a", 8, 11}}) || b[0].Limit != 11 || b[1].Limit != 3 {
		t.Fatal("valid changes")
	}
}
