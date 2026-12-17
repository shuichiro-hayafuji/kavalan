package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func updatedExpense(t *testing.T, f Fact) (*Book, http.Handler, Choice) {
	t.Helper()
	return updatedExpenseWithTTL(t, f, 0)
}
func updatedExpenseWithTTL(t *testing.T, f Fact, ttl time.Duration) (*Book, http.Handler, Choice) {
	t.Helper()
	s := expenseSample()
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	r, err := th.Discuss(t.Context(), s, 0, "出費を比較したい", func(_ context.Context, turn Turn) (string, error) {
		return []string{firstExpense, lessExpense, `{"Answer":"仮の比較"}`}[len(turn.History)], nil
	})
	if err != nil || len(r.ExpensePlans) != 3 {
		t.Fatal(err)
	}
	if ttl > 0 {
		th.expires = time.Now().Add(ttl)
	}
	rev, err := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: f, Evidence: Evidence{Source: "private-source"}, Select: true}}})
	if err != nil || rev.ID == "" {
		t.Fatal(err, rev)
	}
	if _, err = b.Import(ConfirmImport{rev.ID, rev.Version, "other-device"}); err != nil {
		t.Fatal(err)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if !write {
			t.Fatal("本人操作が必要")
		}
		return b, nil
	}, func(context.Context, Turn) (string, error) { t.Fatal("external call"); return "", ErrStep })
	return b, h, Choice{id, s.Version, "refresh", 1, 2}
}

func TestRecheckExpense(t *testing.T) {
	b, h, c := updatedExpense(t, Fact{ID: "pay", Category: "updated", Date: "2032-04-14", Yen: yen(6000), Confidence: "confirmed"})
	saved := b.Snapshot()
	body := encodeChoice(c)
	for _, op := range []string{"confirm", "recheck"} {
		if w := request(h, op, body); w.Code != 409 {
			t.Fatal(op, w.Code)
		}
	}
	w := request(h, "recheck/expense", body)
	var ref refreshedProposal
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ref) != nil || ref.ThreadID == "" || ref.ThreadID == c.ThreadID {
		t.Fatal(w.Code, w.Body.String())
	}
	r := ref.Reply
	if !r.Rechecked || !r.LocalPreview || r.Version != saved.Version || len(r.ExpensePlans) != 2 || r.ExpensePlans[1].Amount != 30000 || !strings.Contains(r.Text, "31000円から1000円") || strings.Contains(w.Body.String(), "private-source") {
		t.Fatal(r.Text)
	}
	th, _ := b.thread(ref.ThreadID)
	if len(th.previous) != 1 || strings.Contains(th.previous[0], "30000") || strings.Contains(th.previous[0], "仮の比較") {
		t.Fatal("history")
	}
	next, err := th.Discuss(t.Context(), saved, r.Revision, "2万円なら？", nil)
	if err != nil || !strings.Contains(next.Text, "2032-04-05") || !strings.Contains(next.Text, "2032-04-14") || !strings.Contains(next.Text, "31000円から11000円") {
		t.Fatal(err, next.Text)
	}
	if !reflect.DeepEqual(saved, b.Snapshot()) {
		t.Fatal("wrote snapshot")
	}
	for _, change := range []func(*Choice){
		func(x *Choice) { x.Number = 0 }, func(x *Choice) { x.Number = 3 }, func(x *Choice) { x.Revision++ }, func(x *Choice) { x.ThreadID = ref.ThreadID }, func(x *Choice) { x.Version = saved.Version }, func(x *Choice) { x.OperationID = "other-device" },
	} {
		bad := c
		change(&bad)
		if w := request(h, "recheck/expense", encodeChoice(bad)); w.Code != 409 {
			t.Fatal(w.Code)
		}
	}
	b.previous.expires = time.Now().Add(-time.Second)
	if request(h, "recheck/expense", body).Code != 409 {
		t.Fatal("expired")
	}
}

func TestRecheckExpenseOverlap(t *testing.T) {
	b, h, c := updatedExpense(t, Fact{ID: "other", Category: "private-bill", Date: "2032-04-05", Yen: yen(-30000), Confidence: "estimated"})
	saved := b.Snapshot()
	w := request(h, "recheck/expense", encodeChoice(c))
	var ref refreshedProposal
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ref) != nil || ref.ThreadID == "" || !ref.Reply.ExpenseHeld || !strings.Contains(ref.Reply.Text, "同日同額") || len(ref.Reply.ExpensePlans) > 0 || strings.Contains(w.Body.String(), "private-bill") {
		t.Fatal(w.Code, w.Body.String())
	}
	if !reflect.DeepEqual(saved, b.Snapshot()) {
		t.Fatal("wrote duplicate")
	}
}
