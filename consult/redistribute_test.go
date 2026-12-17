package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func heldSample() Snapshot {
	return Snapshot{Version: "v", Start: "2032-02-13", End: "2032-02-16", Anchor: 15, Opening: 10,
		Facts:     []Fact{{ID: "pay", Category: "入金", Date: "2032-02-15", Yen: yen(20), Confidence: "estimated"}, {ID: "bill", Category: "確定請求", Date: "2032-02-16", Yen: yen(-7), Confidence: "confirmed"}},
		Budgets:   []Budget{{"b", "交通費", "2032-02-13", "2032-02-15", 25, 7, "hold", ""}},
		Purchases: []Purchase{{"p", "b", "2032-02-13", "card", "bill", "見本", 7}}}
}

func TestRedistribute(t *testing.T) {
	for _, tc := range []struct {
		action, mode, payment, deadline string
		closing                         []int64
		need                            int64
	}{
		{"日割り", "daily", "", "2032-02-14", []int64{4, -2, 12, 5}, 2},
		{"指定日に一括", "dated", "2032-02-16", "", []int64{10, 10, 30, 5}, 0},
		{"未配分に戻す", "unknown", "", "", []int64{10, 10, 30, 23}, 0},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			s := heldSample()
			backup := privateDir(t)
			b, e := OpenLocalBook(privateDir(t), backup, s)
			if e != nil {
				t.Fatal(e)
			}
			id, _ := b.StartThread()
			th, _ := b.thread(id)
			old := b.Snapshot()
			var rev uint64
			ask := func(text string) Reply {
				r, e := th.Discuss(t.Context(), old, rev, text, nil)
				if e != nil {
					t.Fatal(text, e)
				}
				rev++
				return r
			}
			initial := ask("確保済みの予算を変更")
			if len(initial.DraftChoices) != 1 {
				t.Fatal(initial)
			}
			menu := ask(initial.DraftChoices[0])
			if len(menu.DraftChoices) != 3 {
				t.Fatal(menu)
			}
			var r Reply
			for _, q := range menu.DraftChoices {
				if strings.HasSuffix(q, tc.action) {
					r = ask(q)
				}
			}
			if tc.mode == "dated" {
				for _, q := range []string{"2032-02-12", "2032-02-30", "2月17日"} {
					if len(r.Proposals) > 0 || r.holdDate == nil {
						t.Fatal(r)
					}
					r = ask(q)
				}
				if len(r.Proposals) > 0 || r.holdDate == nil {
					t.Fatal(r)
				}
				r = ask("2月16日")
			}
			if len(r.Proposals) != 1 || !reflect.DeepEqual(b.Snapshot(), old) {
				t.Fatal(r)
			}
			c := r.Proposals[0].Result
			if c.Impact.Proposed.FirstDeadline != tc.deadline || c.Impact.Proposed.Total != tc.need || c.Impact.Current.Total != 8 || c.Current.Forecast.Days[0].Closing != -8 {
				t.Fatal(c.Impact)
			}
			if tc.mode == "dated" && (len(c.Impact.Payments) != 1 || c.Impact.Payments[0].Date != tc.payment) {
				t.Fatal(c.Impact)
			}
			if tc.mode == "unknown" && (c.Proposed.Undated["b"] != 18 || !strings.Contains(r.Text, "計算外")) {
				t.Fatal(r)
			}
			for i, n := range tc.closing {
				if c.Proposed.Forecast.Days[i].Closing != n || c.Required.Days[i].Closing != []int64{10, 10, 30, 23}[i] {
					t.Fatal(c)
				}
			}
			for _, v := range modelHistory(th.previous) {
				if strings.Contains(v, "交通費") || strings.Contains(v, "bill") {
					t.Fatal(v)
				}
			}
			choice := Choice{id, s.Version, "apply", rev, 1}
			a, e := b.Adopt(choice)
			if e != nil || !reflect.DeepEqual(a.Current, c.Proposed) {
				t.Fatal(e, a)
			}
			recovered := openTest(t, privateDir(t), backup)
			if _, e = recovered.Adopt(choice); e != nil {
				t.Fatal(e)
			}
			now := recovered.Snapshot()
			old.Budgets[0].Mode, old.Budgets[0].Payment = tc.mode, tc.payment
			if !reflect.DeepEqual(old.Budgets, now.Budgets) || !reflect.DeepEqual(old.Purchases, now.Purchases) || !reflect.DeepEqual(old.Facts, now.Facts) {
				t.Fatal(now)
			}
		})
	}
}

func TestRedistributeScope(t *testing.T) {
	s := heldSample()
	s.Budgets[0].Limit = 26
	r, e := s.Discuss(t.Context(), "確保済みの交通費を日割りにして", nil)
	if e != nil || !strings.Contains(r.Text, "1日7円") || !strings.Contains(r.Text, "1日6円") {
		t.Fatal(e, r)
	}
	r, e = s.Discuss(t.Context(), "確保済みの交通費を2032-02-16に一括", nil)
	if e != nil || len(r.Proposals) != 1 {
		t.Fatal(e, r)
	}
	d := r.Proposals[0].Result.Differences
	d[0].Hold.Payment = "2032-02-12"
	if _, e = s.prepareProposal(d); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	s.ForecastStart, s.AsOf, s.BalanceSource = "2032-02-14", "2032-02-14T10:00:00+09:00", "demo"
	r, e = s.Discuss(t.Context(), "残額を均等に", cardSteps(t, `{"HoldPreview":{"Version":"v","Category":"交通費","Mode":"daily"}}`))
	if e != nil || !r.LocalPreview || len(r.Proposals) != 1 || r.Proposals[0].Result.Proposed.Forecast.Days[0].Closing != 0 {
		t.Fatal(e, r)
	}
	for _, q := range []HoldPreview{{Version: "v", Mode: "other"}, {Version: "v", Mode: "daily", Payment: s.End}} {
		if _, e = s.previewHold(q); !errors.Is(e, ErrChange) {
			t.Fatal(q, e)
		}
	}
}
