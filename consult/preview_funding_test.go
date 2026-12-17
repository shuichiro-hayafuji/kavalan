package consult

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func homeProposal(_ context.Context, t Turn) (string, error) {
	if len(t.History) == 0 {
		return `{"Preview":{"Version":"v","Changes":[{"ID":"home","Limit":13}]}}`, nil
	}
	return `{"Answer":"本文中の数字999円"}`, nil
}

func TestPreviewFundingDeadlines(t *testing.T) {
	seed := fundingFixture()
	seed.Facts = append(seed.Facts, Fact{ID: "pending", Category: "見本", Date: "", Yen: nil, Confidence: "unknown"})
	seed.Budgets = append(seed.Budgets, Budget{ID: "open", Category: "未定", Start: seed.Start, End: "2032-02-14", Mode: "unknown", Limit: 3})
	b, e := NewBook(seed)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	thread, _ := b.thread(id)
	s := b.Snapshot()
	first, e := thread.Discuss(t.Context(), s, 0, "日用品を13円に", homeProposal)
	if e != nil || len(first.Proposals) != 1 {
		t.Fatal(e)
	}
	r, e := thread.Discuss(t.Context(), s, 1, "この案だと副業はいくら必要？", nil)
	if e != nil || !r.LocalPreview || len(r.Funding) != 1 || len(r.Proposals) != 1 {
		t.Fatal(r.Text, e)
	}
	f := r.Funding[0]
	if f.UnknownFacts != 1 || f.Unknown.MissingAmount != 1 || f.CurrentUndated != 1 || f.ProposedUndated != 1 || !f.BudgetPreview || f.Current.Total != 10 || f.Proposed.Total != 0 || len(f.Proposed.Deadlines) != 0 || !strings.Contains(r.Text, "期限はありません") {
		t.Fatal(r.Text, f)
	}
	without, e := thread.Discuss(t.Context(), s, 2, "この案で見込み入金をすべて除くと副業はいつまでにいくら必要？", nil)
	if e != nil || len(without.Funding) != 1 {
		t.Fatal(e)
	}
	w := without.Funding[0]
	if !w.ExcludeEstimatedIncome || w.ExcludedCount != 1 || w.Current.Total != 15 || w.Proposed.Total != 5 || !reflect.DeepEqual(w.Proposed.Deadlines, []Deadline{{Date: "2032-03-15", Additional: 5, Cumulative: 5}}) || !reflect.DeepEqual(w.Current.Deadlines, []Deadline{{Date: "2032-02-13", Additional: 10, Cumulative: 10}, {Date: "2032-03-15", Additional: 5, Cumulative: 15}}) {
		t.Fatal(w)
	}
	if !reflect.DeepEqual(s, b.Snapshot()) || !reflect.DeepEqual(first.Proposals, without.Proposals) {
		t.Fatal("modified original")
	}
	if _, e = b.Adopt(Choice{id, s.Version, "old", 1, 1}); e != ErrStale {
		t.Fatal(e)
	}
	saved, e := b.Adopt(Choice{id, s.Version, "new", without.Revision, 1})
	if e != nil || saved.Coverage.Total != 0 || !reflect.DeepEqual(saved.Current, first.Proposals[0].Result.Proposed) || !reflect.DeepEqual(s.Facts, b.Snapshot().Facts) {
		t.Fatal("adoption", e)
	}
}

func TestPreviewFundingSelectAlternative(t *testing.T) {
	s := fixture()
	var thread Thread
	for i, q := range []string{"2案を比較", "副業はいくら必要？", "3案目だと副業はいつ必要？", "２案目なら副業はいくら必要？"} {
		var model Next
		if i == 0 {
			model = twoOptions
		}
		r, e := thread.Discuss(t.Context(), s, uint64(i), q, model)
		if e != nil {
			t.Fatal(e)
		}
		if i < 3 {
			if len(r.Funding) != 0 || len(r.Proposals) != 2 {
				t.Fatal(i, r.Text)
			}
		} else {
			if len(r.Funding) != 1 || len(r.Proposals) != 1 || len(r.Proposals[0].Result.Differences) != 2 || !strings.Contains(r.Text, "支払日未定") {
				t.Fatal(r.Text)
			}
		}
	}
}

func TestPreviewFundingContext(t *testing.T) {
	s := fundingFixture()
	var thread Thread
	empty, e := thread.Discuss(t.Context(), s, 0, "この案だと副業はいくら必要？", nil)
	if e != nil || len(empty.Funding) != 0 || !strings.Contains(empty.Text, "直前の予算案がありません") {
		t.Fatal(e)
	}
	s.Budgets[0].Category = "食費"
	if _, e = thread.Discuss(t.Context(), s, 1, "食費を変更", homeProposal); e != nil {
		t.Fatal(e)
	}
	changed := s
	changed.Version = "updated"
	if _, e = thread.Discuss(t.Context(), changed, 2, "副業はいつ必要？", nil); e != ErrStale {
		t.Fatal(e)
	}
	r, e := thread.Discuss(t.Context(), s, 2, "食費を維持したまま、この案だと副業はいくら必要？", nil)
	if e != nil || len(r.Funding)+len(r.Proposals) != 0 || !strings.Contains(r.Text, "食費も変更") {
		t.Fatal(r.Text, e)
	}
}

func TestPreviewFundingKeepConditions(t *testing.T) {
	for _, food := range []bool{false, true} {
		s := fixture()
		s.Facts = append(s.Facts, Fact{ID: "extra", Category: "見込み", Date: "2032-02-14", Yen: yen(10), Confidence: "estimated"})
		if food {
			s.Budgets[1].Category = "食費"
		}
		var th Thread
		if _, e := th.Discuss(t.Context(), s, 0, "比較", twoOptions); e != nil {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, "食費を維持して、見込み入金を除くと副業はいくら必要？", nil)
		if e != nil || len(r.Funding) != 0 || !strings.Contains(r.Text, "見込み入金を除いて") {
			t.Fatal(r.Text, e)
		}
		r, e = th.Discuss(t.Context(), s, 2, "２案目", nil)
		if e != nil {
			t.Fatal(e)
		}
		if food {
			if len(r.Funding)+len(r.Proposals) > 0 || !strings.Contains(r.Text, "食費も変更") {
				t.Fatal(r.Text)
			}
		} else if len(r.Funding) != 1 || !r.Funding[0].ExcludeEstimatedIncome || r.Funding[0].ExcludedCount != 1 || !strings.Contains(r.Text, "食費は維持") {
			t.Fatal(r.Text)
		}
	}
}
