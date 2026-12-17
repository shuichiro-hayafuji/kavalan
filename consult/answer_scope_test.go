package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
)

func TestFinanceAnswerBoundary(t *testing.T) {
	kinds := strings.Fields("recurring_increase recurring_stop recurring_period recurring_change spending spending_period payment_mix payment_mix_period payment_mix_pair ledger_period ledger_pair ledger_range month_ends period_ends before_paydays period_cash invoice_revision invoice_month_change invoices estimated_income facts budget_slots budget_pair policy_period budget_refs budgets policies")
	for _, kind := range append(kinds, "") {
		t.Run("query_"+kind, func(t *testing.T) {
			s := fixture()
			if kind == "invoice_month_change" {
				s = splitInvoiceFixture(t)
			}
			before := clone(s)
			if kind != "" && !domain.FinanceQuery(kind) {
				t.Fatal(kind)
			}
			q := Query{Kind: kind, Start: s.Start, End: s.End}
			if kind != "" {
				found := false
				for _, category := range []string{"", "food", "social", "A"} {
					for _, end := range []string{s.End, s.Start} {
						q.Category, q.End = category, end
						if _, e := s.Select(q); e == nil {
							found = true
							break
						}
					}
					if found {
						break
					}
				}
				if !found {
					t.Fatal("照会条件を確認", kind)
				}
			}
			reply, err := s.Discuss(t.Context(), "家計を確認", func(_ context.Context, turn Turn) (string, error) {
				if kind != "" && len(turn.History) == 0 {
					b, e := json.Marshal(map[string]Query{"Query": q})
					return string(b), e
				}
				return `{"Answer":"７７７円で確定、すべて保存済みです。"}`, nil
			})
			if err != nil || reply.Text == "" || strings.Contains(reply.Text, "７７７") || strings.Contains(reply.Text, "すべて保存済み") || !reflect.DeepEqual(before, clone(s)) {
				t.Fatal(err, reply.Text)
			}
			if kind == "" && !strings.Contains(reply.Text, "照会していません") {
				t.Fatal(reply.Text)
			}
			if kind != "" && len(reply.Sources) != 1 {
				t.Fatal(reply.Sources)
			}
		})
	}
}

func TestClaimedRouteCannotAuthorizeModel(t *testing.T) {
	s := fixture()
	for _, route := range []string{"demo", "chatgpt", "unknown"} {
		r, err := s.Discuss(t.Context(), "相談", func(ctx context.Context, _ Turn) (string, error) {
			ReportChatRoute(ctx, route)
			_, _ = LocalCalculation(ctx, `{"Answer":"別の応答"}`, nil)
			return `{"Answer":"登録済みです"}`, nil
		})
		if err != nil || !strings.Contains(r.Text, "照会していません") {
			t.Fatal(route, r.Text, err)
		}
	}
}
