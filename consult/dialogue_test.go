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

func TestModelLoop(t *testing.T) {
	s := fixture()
	calls := 0
	next := func(_ context.Context, turn Turn) (string, error) {
		calls++
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"budgets","Start":"2032-02-13","End":"2032-02-14","Category":"social"}}`, nil
		case 1:
			var result Selection
			if err := json.Unmarshal([]byte(turn.History[0].Result), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Budgets) != 1 || result.Budgets[0].ID != "s" {
				t.Fatal(result)
			}
			// 取得した予算の支払日を次の照会に使う。
			b, _ := json.Marshal(map[string]any{"Query": Query{Kind: "facts", Start: result.Budgets[0].Payment, End: turn.End}})
			return string(b), nil
		case 2:
			var result Selection
			if err := json.Unmarshal([]byte(turn.History[1].Result), &result); err != nil || len(result.Facts) != 2 {
				t.Fatal(result, err)
			}
			return `{"Preview":{"Version":"v1","Changes":[{"ID":"s","Limit":10}]}}`, nil
		case 3:
			var c Comparison
			if err := json.Unmarshal([]byte(turn.History[2].Result), &c); err != nil || c.Current.Forecast.Periods[1].Additional != 15 || c.Proposed.Forecast.Periods[1].Additional != 0 {
				t.Fatal(c, err)
			}
			return `{"Answer":"確認できた範囲では不足を解消できます。金額が未確認の支払いがあります。"}`, nil
		default:
			t.Fatal("想定外の追加呼び出し")
			return "", nil
		}
	}
	reply, err := s.Discuss(context.Background(), "食費を維持して交際費を見直したい", next)
	if len(reply.Sources) != 3 || reply.Sources[0].Title != "予算" || reply.Sources[0].Scope != "social ・ 2032-02-13〜2032-02-14" || reply.Sources[1].Title != "入出金予定" || !strings.Contains(reply.Sources[1].Detail, "未確認2件。残高計算の対象外は2件。日付未定の1件") || reply.Sources[2].Title != "予算変更の試算" {
		t.Fatal(reply.Sources)
	}
	if err != nil || calls != 4 || len(reply.Proposals) != 1 || reply.Text == "" || !reflect.DeepEqual(s, fixture()) {
		t.Fatal(reply, err)
	}
}

func TestModelLimits(t *testing.T) {
	s := fixture()
	for _, tc := range []struct {
		raw  string
		want error
	}{
		{`{"Confirm":{}}`, ErrStep},
		{`{"Answer":"ok","UI":"change"}`, ErrStep},
		{`{"Answer":"ok","Query":{}}`, ErrStep},
		{`{"Preview":{"Version":"old"}}`, ErrStale},
		{`{"Query":{"Kind":"facts","Start":"2032-02-13","End":"2032-02-16"}}`, ErrLimit},
		{`{"Answer":"ok"}{}`, ErrStep},
		{`{"Preview":{"Version":"v1","Changes":[{"ID":"x","Limit":1}]}}`, ErrChange},
	} {
		calls := 0
		got, err := s.Discuss(context.Background(), "相談", func(context.Context, Turn) (string, error) { calls++; return tc.raw, nil })
		if !errors.Is(err, tc.want) || calls > 7 || got.Text != "" || len(got.Proposals) != 0 {
			t.Fatal(tc, err, calls)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err := s.Discuss(ctx, "相談", func(context.Context, Turn) (string, error) { cancel(); return `{"Answer":"ok"}`, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestChatEndpoint(t *testing.T) {
	s := fixture()
	calls := 0
	next := func(ctx context.Context, turn Turn) (string, error) {
		calls++
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("期限なし")
		}
		if len(turn.History) == 0 {
			return `{"Preview":{"Version":"v1","Changes":[{"ID":"s","Limit":10}]}}`, nil
		}
		return `{"Answer":"試算しました。"}`, nil
	}
	load := func(*http.Request) (Snapshot, error) { return s, nil }
	h := WithDialogue(load, next)
	const body = `{"Question":"交際費だけを変更すると？"}`
	w := request(h, "consult/chat", body)
	var reply Reply
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.Proposals) != 1 || reply.Proposals[0].Result.Proposed.Forecast.Days[3].Closing != 0 {
		t.Fatal(w)
	}
	if request(Handler(load), "consult/chat", body).Code != 404 {
		t.Fatal("モデル未設定")
	}
	denied := WithDialogue(func(*http.Request) (Snapshot, error) { return Snapshot{}, ErrUnauthorized }, next)
	if request(denied, "consult/chat", body).Code != 401 || request(h, "consult/chat", `{"Question":"x","Version":"v2"}`).Code != 400 || calls != 2 {
		t.Fatal(calls)
	}
	failed := WithDialogue(load, func(context.Context, Turn) (string, error) { return "", errors.New("private") })
	if w := request(failed, "consult/chat", body); w.Code != 502 || w.Body.Len() != 0 {
		t.Fatal(w)
	}
}

func TestSourcesScopeAndHistory(t *testing.T) {
	s := fixture()
	s.Policies = map[string]string{"s": "secret-note"}
	var thread Thread
	next := func(_ context.Context, t Turn) (string, error) {
		if len(t.Previous) > 0 || len(t.History) > 0 {
			return `{"Answer":"ok"}`, nil
		}
		return `{"Query":{"Kind":"policies","Start":"2032-02-13","End":"2032-02-13","Category":"social"}}`, nil
	}
	for i := 0; i < 11; i++ {
		r, err := thread.Discuss(t.Context(), s, uint64(i), "question", next)
		if err != nil || r.PreviousCount != min(8, i) || r.Sources == nil {
			t.Fatal(r, err)
		}
		if i == 0 {
			b, _ := json.Marshal(r.Sources)
			if len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Detail, "方針1件") || strings.Contains(string(b), "secret-note") {
				t.Fatal(r.Sources)
			}
		} else if len(r.Sources) != 0 {
			t.Fatal(r.Sources)
		}
	}
	_, err := s.Discuss(t.Context(), "question", func(context.Context, Turn) (string, error) { return `{"Answer":"ok","Sources":[]}`, nil })
	if !errors.Is(err, ErrStep) {
		t.Fatal(err)
	}
}
