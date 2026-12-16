package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestConsultationParity(t *testing.T) {
	s := fixture()
	s.DefaultPolicies = map[string]string{"food": "通常の方針"}
	s.PolicyWindows = []PolicyWindow{{Category: "food", Start: s.Start, End: s.Start, Pause: true}}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	th, err := b.thread(id)
	if err != nil {
		t.Fatal(err)
	}
	old := b.Snapshot()
	for _, raw := range []string{`{"Confirm":{"ID":"x"}}`, `{"Policy":{"Text":"毎月"}}`, `{"UI":{"Screen":"other"}}`, `{"Query":{},"Answer":"ok"}`} {
		if _, err := th.Discuss(t.Context(), s, 0, "今回だけ", cardSteps(t, raw)); err != ErrStep {
			t.Fatal(err)
		}
	}
	first, err := th.Discuss(t.Context(), s, 0, "今回だけの希望", cardSteps(t, `{"Answer":"推定した希望"}`))
	if err != nil {
		t.Fatal(err)
	}
	q := Query{"policies", "2032-02-14", "2032-02-14", "food"}
	screen, err := s.Select(q)
	if err != nil || screen.Policies["f"] != "通常の方針" {
		t.Fatal(err)
	}
	call := func(_ context.Context, in Turn) (string, error) {
		if len(in.Previous) != 0 {
			t.Fatal("history leak")
		}
		if len(in.History) == 0 {
			return `{"Query":{"Kind":"policies","Start":"2032-02-14","End":"2032-02-14","Category":"food"}}`, nil
		}
		var actual Selection
		if json.Unmarshal([]byte(in.History[0].Result), &actual) != nil || !reflect.DeepEqual(actual.Policies, screen.Policies) || !reflect.DeepEqual(actual.PolicyScopes, screen.PolicyScopes) {
			t.Fatal("policy mismatch")
		}
		return `{"Answer":"確認しました"}`, nil
	}
	_, err = th.Discuss(t.Context(), s, first.Revision, "別の相談。方針は？", call)
	if err != nil || !reflect.DeepEqual(b.Snapshot(), old) {
		t.Fatal(err)
	}
}

func TestConsultationScope(t *testing.T) {
	var th Thread
	s := fixture()
	r, err := th.Discuss(t.Context(), s, 0, "今回だけの条件", cardSteps(t, `{"Answer":"推定した条件"}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = th.Discuss(t.Context(), s, r.Revision, "続き", func(_ context.Context, turn Turn) (string, error) {
		var item struct{ Scope, AnswerSource, Question, Answer string }
		if len(turn.Previous) != 1 || json.Unmarshal([]byte(turn.Previous[0]), &item) != nil || item.Scope != "current_consultation_only" || item.AnswerSource != "unconfirmed_response" || item.Question != "今回だけの条件" || item.Answer != "推定した条件" {
			t.Fatal("scope")
		}
		return `{"Answer":"了解"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := modelHistory([]string{"invalid"}); len(got) != 0 {
		t.Fatal("malformed history")
	}
}
