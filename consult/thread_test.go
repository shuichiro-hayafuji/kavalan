package consult

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestFollowUp(t *testing.T) {
	thread := new(Thread)
	s := fixture()
	next := func(_ context.Context, in Turn) (string, error) {
		if len(in.History) > 0 {
			return `{"Answer":"交際費だけを変更した案です。"}`, nil
		}
		if len(in.Previous) == 0 {
			return `{"Preview":{"Version":"v1","Changes":[{"ID":"s","Limit":10}]}}`, nil
		}
		var past historyItem
		if len(in.Previous) != 1 || json.Unmarshal([]byte(in.Previous[0]), &past) != nil || !strings.Contains(past.Question, "食費は維持") || in.Question != "では5円で" {
			t.Fatal(in)
		}
		if len(past.Alternatives) != 1 || len(past.Alternatives[0]) != 1 {
			t.Fatal(past)
		}
		prior := past.Alternatives[0][0]
		if prior.Category != "social" || prior.Start != "2032-02-13" || prior.End != "2032-02-14" || prior.After != 10 {
			t.Fatal(prior)
		}
		msg, _ := json.Marshal(map[string]any{"Preview": Preview{in.Version, []Change{{prior.ID, yen(5)}}}})
		return string(msg), nil
	}
	h := WithThreads(func(*http.Request) (Snapshot, error) { return s, nil }, next, func(_ *http.Request, id string) (*Thread, error) {
		if id != "mine" {
			return nil, ErrUnauthorized
		}
		return thread, nil
	})
	const first = `{"Question":"食費は維持して交際費を減らしたい","ThreadID":"mine"}`
	const second = `{"Question":"では5円で","ThreadID":"mine","Revision":1}`
	if w := request(h, "consult/chat", first); w.Code != 200 {
		t.Fatal(w)
	}
	if w := request(h, "consult/chat", first); w.Code != 409 {
		t.Fatal(w)
	}
	if w := request(h, "consult/chat", strings.Replace(second, "mine", "other", 1)); w.Code != 404 {
		t.Fatal(w)
	}
	s.Version = "v2"
	if w := request(h, "consult/chat", second); w.Code != 409 {
		t.Fatal(w)
	}
	s.Version = "v1"
	w := request(h, "consult/chat", second)
	var reply Reply
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Revision != 2 || len(reply.Proposals) != 1 {
		t.Fatal(w)
	}
	expected := []Difference{{ID: "s", Category: "social", Start: "2032-02-13", End: "2032-02-14", Before: 25, After: 5, Delta: -20}}
	if !reflect.DeepEqual(reply.Proposals[0].Result.Differences, expected) || !reflect.DeepEqual(s, fixture()) {
		t.Fatal(reply)
	}
}

func TestConcurrentFollowUp(t *testing.T) {
	thread := new(Thread)
	entered := make(chan struct{}, 2)
	proceed := make(chan struct{})
	results := make(chan error, 2)
	next := func(context.Context, Turn) (string, error) {
		entered <- struct{}{}
		<-proceed
		return `{"Answer":"回答"}`, nil
	}
	for i := 0; i < 2; i++ {
		go func() { _, err := thread.Discuss(context.Background(), fixture(), 0, "相談", next); results <- err }()
	}
	<-entered
	<-entered
	close(proceed)
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, ErrStale)) || (b == nil && errors.Is(a, ErrStale))) {
		t.Fatal(a, b)
	}
}

func TestHistoryWindowAndFailure(t *testing.T) {
	thread := new(Thread)
	ctx := context.Background()
	s := fixture()
	if _, err := thread.Discuss(ctx, s, 0, "失敗", func(context.Context, Turn) (string, error) { return "", errors.New("failed") }); !errors.Is(err, ErrModel) {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		question := "追加"
		if i == 0 {
			question = "最初の条件"
		}
		r, err := thread.Discuss(ctx, s, uint64(i), question, func(_ context.Context, in Turn) (string, error) {
			if len(in.Previous) != min(i, 8) {
				t.Fatal(i, in)
			}
			if i != 0 {
				if !strings.Contains(in.Previous[0], "最初の条件") {
					t.Fatal(in)
				}
				in.Previous[0] = "書き換え"
			}
			return `{"Answer":"回答"}`, nil
		})
		if err != nil || r.Revision != uint64(i+1) {
			t.Fatal(r, err)
		}
	}
}
