package consult

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestBalanceAnswerBasis(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{
		{"period_ends", "未確認の入出金"},
		{"month_ends", "該当する期末日はありません"},
		{"before_paydays", "給与予定はありません"},
		{"period_cash", "見込み出金1件"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s := fixture()
			s.Facts[0].Confidence = "estimated"
			steps := []any{
				map[string]any{"Query": Query{tc.kind, s.Start, s.End, ""}},
				map[string]any{"Query": Query{"period_cash", s.Start, s.End, ""}},
				map[string]any{"Preview": map[string]any{"Version": "v1", "Changes": []map[string]any{{"ID": "s", "Limit": 10}}}},
				map[string]any{"Answer": "確定額は777円です"},
			}
			r, err := s.Discuss(t.Context(), "残高を比較", func(_ context.Context, v Turn) (string, error) {
				b, e := json.Marshal(steps[len(v.History)])
				return string(b), e
			})
			if err != nil || len(r.Proposals) != 1 || len(r.Sources) != 3 ||
				strings.Contains(r.Text, "777") || !strings.Contains(r.Text, tc.want) || !strings.Contains(r.Text, s.End) ||
				!strings.Contains(r.Text, BalanceDateTitle(tc.kind)) || strings.Count(r.Text, BalanceDateTitle("period_cash")) != 1 || s.Budgets[1].Limit != 25 {
				t.Fatal(err, r.Text)
			}
		})
	}
}

func TestConfirmedBalanceConversation(t *testing.T) {
	s := fixture()
	s.Facts = s.Facts[:1]
	s.Budgets = s.Budgets[:1]
	r, e := s.Discuss(t.Context(), "相談", func(_ context.Context, v Turn) (string, error) {
		if len(v.History) == 0 {
			return `{"Query":{"Kind":"period_cash","Start":"2032-02-13","End":"2032-02-16"}}`, nil
		}
		return `{"Answer":"確認しました"}`, nil
	})
	if e != nil || r.Text != "確認しました" {
		t.Fatal(e, r.Text)
	}
}
