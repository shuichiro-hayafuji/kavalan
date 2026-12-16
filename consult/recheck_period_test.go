package consult

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestRecheckPeriod(t *testing.T) {
	for _, tc := range []struct {
		unit, label                string
		amount, before, after, cut int64
		restore                    bool
	}{
		{"remaining", "残り301円（期間総額306円）", 301, 10, 80, 0, false},
		{"total", "期間総額306円（残り301円）", 306, 80, 10, 20, false},
		{"remaining", "残り301円（期間総額306円）", 301, 10, 20, 10, true},
		{"total", "期間総額306円（残り301円）", 306, 20, 10, 20, true},
	} {
		s := ordinaryRoomFixture()
		s.Budgets[0].Spent = 5
		s.Facts[0].Yen = yen(tc.before)
		b, e := NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		id, _ := b.StartThread()
		th, _ := b.thread(id)
		_, e = th.Discuss(t.Context(), s, 0, "調整", cardSteps(t,
			`{"Query":{"Kind":"policies","Category":"食費","Start":"2032-04-15","End":"2032-04-15"}}`,
			`{"Query":{"Kind":"policies","Category":"交際費","Start":"2032-04-15","End":"2032-04-15"}}`,
			fmt.Sprintf(`{"PeriodPreview":{"Version":"v","BudgetID":"food","Unit":%q,"Yen":%d,"OffsetBudgetID":"social"}}`, tc.unit, tc.amount)))
		if e != nil {
			t.Fatal(e)
		}
		change := func(id string, revision uint64, newIncome int64, op string) refreshedProposal {
			t.Helper()
			snap := b.Snapshot()
			row := snap.Facts[0]
			row.Yen = yen(newIncome)
			rev, e := b.ReviewFacts(Intake{Version: snap.Version, Rows: []Candidate{{Fact: row, Select: true, Evidence: Evidence{Source: "訂正"}}}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = b.Import(ConfirmImport{rev.ID, snap.Version, op}); e != nil {
				t.Fatal(e)
			}
			choice := Choice{id, snap.Version, "old" + op, revision, 1}
			if _, e = b.Adopt(choice); e != ErrStale {
				t.Fatal(e)
			}
			re, e := b.recheck(choice)
			if e != nil || len(re.Reply.DraftChoices) == 0 || re.Reply.DraftChoices[0] != adjustOffset || !strings.Contains(re.Reply.Text, tc.label) {
				t.Fatal(tc, e, re.Reply.Text)
			}
			if !reflect.DeepEqual(re.Reply.FactWindows, b.Snapshot().factWindows(&re.Reply)) {
				t.Fatal("最新の入出金の集計がありません")
			}
			return re
		}
		ref := change(id, 1, tc.after, "one")
		current := b.Snapshot()
		th, _ = b.thread(ref.ThreadID)
		r, e := th.Discuss(t.Context(), current, 1, adjustOffset, nil)
		if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Daily != nil || !strings.Contains(r.Text, fmt.Sprintf("再調整案　減額%d円", tc.cut)) || !strings.Contains(r.Text, tc.label) || !reflect.DeepEqual(current, b.Snapshot()) {
			t.Fatal(tc, e, r.Text)
		}
		want := tc.cut
		if tc.restore {
			r, e = th.Discuss(t.Context(), current, 2, restoreOffset, nil)
			if e != nil || len(r.Proposals) != 1 {
				t.Fatal(e, r.Text)
			}
			want = 30 - tc.before
		} else {
			ref = change(ref.ThreadID, 2, tc.before, "two")
			current = b.Snapshot()
			r = ref.Reply
		}
		saved, e := b.Adopt(Choice{ref.ThreadID, current.Version, "save", r.Revision, 1})
		if e != nil {
			t.Fatal(e)
		}
		now := b.Snapshot()
		if now.Budgets[0].Limit != 306 || now.Budgets[0].Spent != 5 || now.Budgets[2].Limit != 99-want || !reflect.DeepEqual(now.Facts, current.Facts) || !reflect.DeepEqual(saved.Current.Forecast.Days, r.Proposals[0].Result.Proposed.Forecast.Days) {
			t.Fatal(tc, now.Budgets)
		}
	}
}
