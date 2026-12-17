package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestChatDisclosure(t *testing.T) {
	s := increaseSample()
	s.Facts = []Fact{{ID: "private", Category: "入金", Date: "2032-04-10", Yen: yen(40), Confidence: "estimated"}}
	var th Thread
	calls := 0
	next := func(ctx context.Context, turn Turn) (string, error) {
		calls++
		switch turn.Question {
		case "登録を確認":
			ReportChatRoute(ctx, "chatgpt")
			if len(turn.History) == 0 {
				return increasesQuery, nil
			}
			return `{"IncreaseFunding":{"Version":"v","Through":"2032-04-12","AvailableFrom":"2032-04-10","TrialNet":40}}`, nil
		case "模擬":
			ReportChatRoute(ctx, "demo")
		case "説明":
			ReportChatRoute(ctx, "chatgpt")
		}
		return `{"Answer":"回答"}`, nil
	}
	h := WithThreads(func(*http.Request) (Snapshot, error) { return s, nil }, next, func(*http.Request, string) (*Thread, error) { return &th, nil })
	for i, tc := range []struct {
		q              string
		expected       ChatDisclosure
		calls, sources int
	}{
		{"次に増額する支出は？", ChatDisclosure{Route: "local"}, 0, 1},
		{"登録を確認", ChatDisclosure{Route: "chatgpt", Calls: 2, Previous: 1, Results: 1}, 2, 2},
		{"別の収入として再試算", ChatDisclosure{Route: "local"}, 2, 1},
		{"説明", ChatDisclosure{Route: "chatgpt", Calls: 1, Previous: 3}, 3, 0},
		{"模擬", ChatDisclosure{Route: "demo"}, 4, 0},
		{"未指定", ChatDisclosure{Route: "unknown"}, 5, 0},
	} {
		data, _ := json.Marshal(map[string]any{"ThreadID": "mine", "Question": tc.q, "Revision": i})
		w := request(h, "consult/chat", string(data))
		var r Reply
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Disclosure == nil || *r.Disclosure != tc.expected || calls != tc.calls || len(r.Sources) != tc.sources || r.Sources == nil {
			t.Fatal(i, w.Code, r.Disclosure, calls, len(r.Sources))
		}
	}
	if _, e := parseStep(`{"Answer":"ok","Disclosure":{"Route":"local"}}`); e != ErrStep {
		t.Fatal(e)
	}
}

func TestChatDisclosureConcurrent(t *testing.T) {
	h := WithDialogue(func(*http.Request) (Snapshot, error) { return fixture(), nil }, func(ctx context.Context, turn Turn) (string, error) {
		ReportChatRoute(ctx, turn.Question)
		return `{"Answer":"回答"}`, nil
	})
	for _, route := range []string{"demo", "chatgpt", "unknown"} {
		t.Run(route, func(t *testing.T) {
			t.Parallel()
			w := request(h, "consult/chat", `{"Question":"`+route+`"}`)
			var r Reply
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Disclosure == nil || r.Disclosure.Route != route {
				t.Fatal(w.Code, r.Disclosure)
			}
		})
	}
}
