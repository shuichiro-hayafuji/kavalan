package consult

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestUncertainFactAnswer(t *testing.T) {
	for _, tc := range []struct{ name, category, want string }{{"missing", "bill", "未確認"}, {"undated", "salary", "日付未定"}, {"estimate", "estimate", "見込み"}, {"empty", "absent", "該当する入出金予定がありません"}} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture()
			s.Facts = append(s.Facts, Fact{ID: "estimate", Category: "estimate", Date: s.Start, Yen: yen(31), Confidence: "estimated"})
			steps := []any{map[string]any{"Query": Query{"facts", s.Start, s.End, tc.category}}, map[string]any{"Query": Query{"facts", s.Start, s.End, "rent"}}, map[string]any{"Answer": "確定済みで777円です"}}
			reply, e := s.Discuss(t.Context(), "入出金の見通し", func(_ context.Context, v Turn) (string, error) {
				b, err := json.Marshal(steps[len(v.History)])
				return string(b), err
			})
			if e != nil || strings.Contains(reply.Text, "777") || !strings.Contains(reply.Text, tc.want) || !strings.Contains(reply.Text, tc.category) || len(reply.Sources) != 2 {
				t.Fatal(e, reply.Text)
			}
		})
	}
}
func TestFactAnswerWithPreview(t *testing.T) {
	s := fixture()
	steps := []string{`{"Query":{"Kind":"facts","Start":"2032-02-13","End":"2032-02-16"}}`, `{"Preview":{"Version":"v1","Changes":[{"ID":"s","Limit":10}]}}`, `{"Answer":"請求額は確定済みで777円です"}`}
	reply, e := s.Discuss(t.Context(), "変更したらどうなる？", func(_ context.Context, v Turn) (string, error) { return steps[len(v.History)], nil })
	if e != nil || strings.Contains(reply.Text, "777") || !strings.Contains(reply.Text, "未確認") || len(reply.Sources) != 2 || len(reply.Proposals) != 1 || s.Budgets[1].Limit != 25 {
		t.Fatal(e, reply.Text)
	}
}
func TestOpenAndConfirmedAnswer(t *testing.T) {
	for _, query := range []bool{false, true} {
		s := fixture()
		reply, e := s.Discuss(t.Context(), "相談", func(_ context.Context, v Turn) (string, error) {
			if query && len(v.History) == 0 {
				return `{"Query":{"Kind":"facts","Category":"rent","Start":"2032-02-13","End":"2032-02-16"}}`, nil
			}
			return `{"Answer":"確認しました"}`, nil
		})
		if e != nil || reply.Text != "確認しました" {
			t.Fatal(e, reply.Text)
		}
	}
}
