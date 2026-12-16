package consult

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestRecheckDailyOffset(t *testing.T) {
	for _, income := range []int64{10, 80} {
		s := ordinaryRoomFixture()
		s.Facts[0].Yen = yen(income)
		b, e := NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		id, _ := b.StartThread()
		th, _ := b.thread(id)
		model := func(_ context.Context, turn Turn) (string, error) {
			if len(turn.History) == 0 {
				return `{"DailyPreview":{"Version":"v","BudgetID":"food","Yen":10,"OffsetBudgetID":"social"}}`, nil
			}
			return `{"Answer":"見本"}`, nil
		}
		initial, e := th.Discuss(t.Context(), s, 0, "食費を日額で指定", model)
		if e != nil || len(initial.Proposals) != 1 {
			t.Fatal(e)
		}
		prior := initial.Proposals[0].Result
		row := s.Facts[0]
		row.Yen = yen(90 - income)
		review, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: row, Select: true, Evidence: Evidence{Source: "訂正"}}}})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = b.Import(ConfirmImport{review.ID, s.Version, "correction"}); e != nil {
			t.Fatal(e)
		}
		corrected := b.Snapshot()
		result, e := b.recheck(Choice{id, s.Version, "old", 1, 1})
		if e != nil || len(result.Reply.Proposals) != 1 {
			t.Fatal(e, result.Reply.Text)
		}
		refreshed := result.Reply.Proposals[0].Result
		d := refreshed.Daily
		if d == nil || d.Offset == nil || d.Days != 30 || d.Yen != 10 || d.Limit != 300 || d.Offset.Reduction != prior.Daily.Offset.Reduction || d.Offset.DailyOnly.Total == prior.Daily.Offset.DailyOnly.Total || !strings.Contains(result.Reply.Text, "元の案の") || !reflect.DeepEqual(refreshed.Differences, prior.Differences) {
			t.Fatal(d, result.Reply.Text)
		}
		if !reflect.DeepEqual(corrected, b.Snapshot()) {
			t.Fatal("recheck wrote to ledger")
		}
		fresh, _ := b.thread(result.ThreadID)
		r, e := fresh.Discuss(t.Context(), corrected, 1, "この案で交際費の上限は？", nil)
		if e != nil || len(r.Rooms) != 1 {
			t.Fatal(e, r.Text)
		}
		r, e = fresh.Discuss(t.Context(), corrected, 2, "見込み入金を含む上限で試算して", nil)
		if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Daily == nil || r.Proposals[0].Result.Daily.Offset != nil || r.Proposals[0].Result.Daily.Yen != 10 {
			t.Fatal(e, r.Text)
		}
	}
}

func TestRecheckDailyIncompatible(t *testing.T) {
	for _, change := range []func(*Snapshot){
		func(s *Snapshot) { s.Budgets[0].Spent++ },
		func(s *Snapshot) {
			s.ForecastStart = "2032-04-16"
			s.AsOf = "2032-04-16T08:00:00+09:00"
			s.BalanceSource = "テスト"
		},
	} {
		s := ordinaryRoomFixture()
		b, e := NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		id, _ := b.StartThread()
		th, _ := b.thread(id)
		if _, e = th.Discuss(t.Context(), s, 0, "食費", ordinaryFood); e != nil {
			t.Fatal(e)
		}
		updated := b.Snapshot()
		change(&updated)
		updated.Version = "updated"
		b.retireThreads(updated, nil)
		b.state = updated
		result, e := b.recheck(Choice{id, s.Version, "old", 1, 1})
		if e != nil || result.ThreadID != "" || len(result.Reply.Proposals) != 0 || !strings.Contains(result.Reply.Text, "相談し直し") {
			t.Fatal(e, result.Reply.Text)
		}
	}
}

func TestRecheckDailyRejectsInconsistentLimit(t *testing.T) {
	s := ordinaryRoomFixture()
	if _, _, e := s.recheckDaily(&dailyBasis{budgetID: "food", yen: 10}, []Difference{{ID: "food", After: 301}}); e != ErrChange {
		t.Fatal(e)
	}
}
