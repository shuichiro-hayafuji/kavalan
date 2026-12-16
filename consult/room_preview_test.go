package consult

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func askRoom(_ context.Context, t Turn) (string, error) {
	if len(t.History) == 0 || t.Question == "複数" && len(t.History) == 1 {
		return `{"Room":{"Version":"v","BudgetID":"home"}}`, nil
	}
	return `{"Answer":"回答内の数字 9999円"}`, nil
}

func TestRoomPreview(t *testing.T) {
	for _, cash := range []int64{0, 10, 20, 40} {
		s := fundingFixture()
		s.Opening = cash
		before := clone(s)
		var th Thread
		a, e := th.Discuss(t.Context(), s, 0, "上限", askRoom)
		if e != nil || len(a.Rooms) != 1 || a.Rooms[0].Maximum != cash {
			t.Fatal(cash, e)
		}
		newer := s
		newer.Version = "changed"
		if _, e = th.Discuss(t.Context(), newer, 1, "この上限で試算して", nil); e != ErrStale {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, "見込み入金を含む上限で試算して", nil)
		if e != nil || !r.LocalPreview || !reflect.DeepEqual(before, s) || r.Revision != 2 {
			t.Fatal(e)
		}
		if cash == 20 {
			if len(r.Proposals) != 0 {
				t.Fatal("no change")
			}
			continue
		}
		if len(r.Proposals) != 1 {
			t.Fatal(cash)
		}
		d := r.Proposals[0].Result.Differences
		if len(d) != 1 || d[0].ID != "home" || d[0].After != cash+3 || d[0].Before != 23 {
			t.Fatal(d)
		}
		again, e := th.Discuss(t.Context(), s, 2, "この上限で試算して", nil)
		if e != nil || len(again.Proposals) > 0 {
			t.Fatal(e)
		}
	}
}

func TestRoomPreviewRequiresUniqueRecentResult(t *testing.T) {
	for _, kind := range []string{"履歴なし", "複数", "不足", "別の質問"} {
		s := fundingFixture()
		if kind == "不足" {
			s.Facts[1].Yen = yen(-100)
		}
		var th Thread
		var revision uint64
		if kind != "履歴なし" {
			if _, e := th.Discuss(t.Context(), s, 0, kind, askRoom); e != nil {
				t.Fatal(e)
			}
			revision++
		}
		if kind == "別の質問" {
			if _, e := th.Discuss(t.Context(), s, 1, kind, func(context.Context, Turn) (string, error) { return `{"Answer":"別の回答"}`, nil }); e != nil {
				t.Fatal(e)
			}
			revision++
		}
		r, e := th.Discuss(t.Context(), s, revision, "その上限で試算して", nil)
		if e != nil || len(r.Proposals) != 0 || !r.LocalPreview {
			t.Fatal(kind, e)
		}
	}
}

func TestRoomIncomeChoice(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"food", "食費", s.Start, s.End, 4, 1, "daily", ""})
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, e := b.StartThread()
	if e != nil {
		t.Fatal(e)
	}
	th, e := b.thread(id)
	if e != nil {
		t.Fatal(e)
	}
	a, e := th.Discuss(t.Context(), b.Snapshot(), 0, "食費を維持", askRoom)
	if e != nil || len(a.Rooms) != 1 {
		t.Fatal(e)
	}
	alt := a.Rooms[0].WithoutIncome
	if alt == nil || !alt.Feasible || alt.Maximum != 2 || alt.WithinBudget != 2 || a.Rooms[0].Maximum != 8 {
		t.Fatal(alt, a.Rooms[0].RoomLimit)
	}
	clarify, e := th.Discuss(t.Context(), s, 1, "この上限で試算して", nil)
	if e != nil || len(clarify.Proposals) != 0 || len(clarify.Rooms) != 1 {
		t.Fatal(e, clarify)
	}
	proposal, e := th.Discuss(t.Context(), s, 2, "見込み入金を除いた上限で試算して", nil)
	if e != nil || len(proposal.Proposals) != 1 || !strings.Contains(proposal.Text, "現行の18円から変更後は0円") || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal(e, proposal)
	}
	diff := proposal.Proposals[0].Result.Differences
	if len(diff) != 1 || diff[0].ID != "home" || diff[0].After != 5 {
		t.Fatal(diff)
	}
	choice := Choice{id, s.Version, "use-limit", proposal.Revision, 1}
	if _, e = b.Adopt(choice); e != nil {
		t.Fatal(e)
	}
	result := b.Snapshot()
	if result.Budgets[0].Limit != 5 || result.Budgets[1] != s.Budgets[1] || !reflect.DeepEqual(result.Facts, s.Facts) {
		t.Fatal("unexpected write")
	}
	out, e := result.Funding(FundingRequest{Version: result.Version, ExcludeEstimatedIncome: true})
	if e != nil || out.Proposed.Total != 0 {
		t.Fatal(e, out.Proposed)
	}
	result.Budgets[0].Limit++
	out, e = result.Funding(FundingRequest{Version: result.Version, ExcludeEstimatedIncome: true})
	if e != nil || out.Proposed.Total != 1 || out.Proposed.Deadlines[0].Date != alt.Boundary {
		t.Fatal(e, out.Proposed)
	}
}

func TestNoPreviewForMissingOrInfeasibleAlternative(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		s := fundingFixture()
		s.Opening = 3
		if confirmed {
			s.Facts[0].Confidence = "confirmed"
		}
		var thread Thread
		reply, e := thread.Discuss(t.Context(), s, 0, "上限", askRoom)
		if e != nil || len(reply.Rooms) != 1 {
			t.Fatal(e)
		}
		alt := reply.Rooms[0].WithoutIncome
		if confirmed && alt != nil || !confirmed && (alt == nil || alt.Feasible || alt.MinimumTotal != 2 || len(alt.Deadlines) != 1) {
			t.Fatal(alt)
		}
		r, e := thread.Discuss(t.Context(), s, 1, "見込み入金を除いた上限で試算して", nil)
		if e != nil || len(r.Proposals) > 0 {
			t.Fatal(r, e)
		}
	}
}
