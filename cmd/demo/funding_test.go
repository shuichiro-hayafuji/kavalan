package main

import (
	"context"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestDemoFunding(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		q    string
		want int64
	}{
		{"副業はいつまでにいくら必要？", 5200},
		{"日用品の5,200円を5月10日払いにしたら副業は？", 2300},
		{"食費の5200円を3月20日払いにしたら副業は？", -1},
		{"日用品の9000円を5月10日払いにしたら副業は？", -1},
		{"日用品の5200円を5月32日払いにしたら副業は？", -1},
		{"副業で入金を登録して", -1},
	} {
		r, e := s.Discuss(context.Background(), tc.q, simulate)
		if e != nil || len(r.Proposals) > 0 {
			t.Fatal(tc, e)
		}
		if tc.want < 0 {
			if len(r.Funding) != 0 {
				t.Fatal(tc)
			}
			continue
		}
		if len(r.Funding) != 1 || r.Funding[0].Proposed.Total != tc.want {
			t.Fatal(tc, r.Text)
		}
	}
}

func TestDelayDiscussion(t *testing.T) {
	s := sample()
	for _, q := range []string{"4月15日の給与が4月16日に遅れたら副業はいくら必要？", "4月15日の給与が入らなかったら、副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if (r.DelayIncome != nil) != strings.Contains(q, "遅れたら") {
			t.Fatal(q, r.DelayIncome)
		}
		if e != nil || len(r.Sources) != 2 || r.Sources[0].Scope != "給与 ・ 2032-04-15" || len(r.Funding) != 1 || r.Funding[0].Proposed.Total <= r.Funding[0].Current.Total || len(r.Proposals) > 0 {
			t.Fatal(q, r, e)
		}
	}
	for _, q := range []string{"給与が遅れたら副業はいくら必要？", "4月15日の賞与が入らなかったら副業はいくら必要？", "4月15日の給与が4月14日に遅れたら副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Funding) > 0 || r.Text == "" {
			t.Fatal(q, r, e)
		}
	}
}

func TestFundingWithoutEstimatedIncome(t *testing.T) {
	s := sample()
	for _, q := range []string{"確定入金だけなら副業はいくら必要？", "見込み入金をすべて除くと副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Funding) != 1 || len(r.Sources) != 1 || r.Funding[0].ExcludedCount != 5 || r.Funding[0].Current.Total != 5200 || r.Funding[0].Proposed.Total != 395700 || len(r.Proposals) != 0 {
			t.Fatal(q, e, r.Text)
		}
	}
	ordinary, e := s.Discuss(t.Context(), "副業はいくら必要？", simulate)
	if e != nil || len(ordinary.Funding) != 1 || ordinary.Funding[0].ExcludeEstimatedIncome || ordinary.Funding[0].Proposed.Total != 5200 {
		t.Fatal(e, ordinary.Text)
	}
}

func TestPendingCardConsultation(t *testing.T) {
	s := sample()
	combined := "未確認分を別払いにして見込み入金も除くと副業はいくら必要？"
	single := "未確認分を別払いにすると副業はいくら必要？"
	noCards, err := s.Discuss(t.Context(), combined, simulate)
	if err != nil || !strings.Contains(noCards.Text, "未確認分はありません") || noCards.Funding[0].Proposed.Total != 395700 {
		t.Fatal(err, noCards.Text)
	}
	s.Schedule.Rules = []consult.Series{{ID: "pass", Category: "test-only", First: "2032-03-21", Last: "2032-03-21", Every: 3, MonthsLater: 1, PaymentDay: 17, Card: "private-label", Yen: -6100}}
	s.Schedule.Bills = []consult.Bill{{Card: "private-label", Payment: "2032-04-18", Amount: 7200}}
	plan, err := consult.BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range plan.Rows {
		s.Facts = append(s.Facts, r.Fact)
	}
	for _, tc := range []struct {
		q        string
		want     int64
		excluded int
	}{{single, 15600, 0}, {combined, 409000, 5}} {
		r, err := s.Discuss(t.Context(), tc.q, func(ctx context.Context, turn consult.Turn) (string, error) {
			for _, x := range turn.History {
				if strings.Contains(x.Result, "private-label") || strings.Contains(x.Result, "test-only") {
					t.Fatal("試算結果にカード名か利用の内訳が含まれています")
				}
			}
			return simulate(ctx, turn)
		})
		if err != nil || len(r.Funding) != 1 || len(r.Sources) != 1 || len(r.Proposals) != 0 {
			t.Fatal(err, r.Text)
		}
		f := r.Funding[0]
		if f.Current.Total != 9500 || f.Proposed.Total != tc.want || !f.SeparatePendingCards || f.PendingCount != 1 || f.PendingAmount != 6100 || f.ExcludedCount != tc.excluded || !strings.Contains(r.Sources[0].Detail, "6100円") {
			t.Fatal(f, r.Sources)
		}
	}
	for _, tc := range []struct {
		question string
		amount   int64
		excluded int
	}{
		{"4月引落のprivate-labelの未確認分を別払いにすると副業はいくら必要？", 6100, 0},
		{"2032年4月引落のprivate-labelの未確認分を別払いにして見込み入金も除くと副業はいくら必要？", 6100, 5},
		{"5月引落のprivate-labelの未確認分を別払いにすると副業はいくら必要？", 0, 0},
		{"4月引落の別カードの未確認分を別払いにすると副業はいくら必要？", 0, 0},
	} {
		r, e := s.Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Funding) != 1 || len(r.Sources) != 1 || r.Funding[0].PendingScope == nil || r.Funding[0].PendingAmount != tc.amount || r.Funding[0].ExcludedCount != tc.excluded || !strings.Contains(r.Sources[0].Detail, r.Funding[0].PendingScope.Month) || !strings.Contains(r.Text, "引落分だけ") {
			t.Fatal(tc, r, e)
		}
	}
	for _, question := range []string{"10月引落のデモの未確認分を別払いにすると副業はいくら必要？", "デモの未確認分を別払いにすると副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), question, simulate)
		if e != nil || len(r.Funding) != 0 || !strings.Contains(r.Text, "登録カード名") {
			t.Fatal(question, r, e)
		}
	}
	s.Facts = s.Facts[len(s.Facts)-2:]
	r, err := s.Discuss(t.Context(), combined, simulate)
	if err != nil || len(r.Funding) != 1 || r.Funding[0].ExcludedCount != 0 || r.Funding[0].Proposed.Total-r.Funding[0].Current.Total != 6100 || strings.Contains(r.Text, "現行と同じ") {
		t.Fatal(err, r.Text)
	}
}

func TestTrialQuestion(t *testing.T) {
	s := sample()
	r, err := s.Discuss(t.Context(), "4月12日に副業の手取り3,000円が入ったらあといくら必要？", simulate)
	if err != nil || len(r.Funding) != 1 || len(r.Proposals) != 0 || len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Detail, "3000円") || !strings.Contains(r.Text, "入金日前に1900円、当日以降にさらに300円") {
		t.Fatal(r.Text, r.Sources, err)
	}
	f := r.Funding[0]
	if f.AvailableFrom != "2032-04-12" || f.Current.Total != 5200 || f.Proposed.Total != 2200 || f.Proposed.BeforeAvailable != 1900 {
		t.Fatal(f)
	}
	for _, question := range []string{"4月12日に副業の手取り0円が入ったら足りる？", "副業の手取り3000円が入ったらあといくら必要？", "12月12日に副業の手取り3000円が入ったら足りる？"} {
		out, err := s.Discuss(t.Context(), question, simulate)
		if err != nil || len(out.Funding) != 0 || out.Text == "" {
			t.Fatal(question, err, out.Text)
		}
	}
}

func TestTrialTiming(t *testing.T) {
	s := sample()
	for _, tc := range []struct{ q, want string }{
		{"4月10日に副業の手取り5200円が入ったら足りる？", "日末残高に不足はありません"},
		{"4月10日に副業の手取り5000円が入ったら足りる？", "当日以降にあと200円"},
		{"4月15日に副業の手取り5200円が入ったら足りる？", "入金日前に5200円の補填が必要"},
		{"副業の手取り3000円が入ったら足りる？", "手取り額と入金日を教えてください"},
	} {
		r, err := s.Discuss(t.Context(), tc.q, simulate)
		if err != nil || !strings.Contains(r.Text, tc.want) || strings.Contains(r.Text, "さらに0円") {
			t.Fatal(tc, err, r.Text)
		}
	}
}

func TestExpenseConsultation(t *testing.T) {
	s := sample()
	const question = "確認待ちの支出を含めると副業はいつまでにいくら必要？"
	none, e := s.Discuss(t.Context(), question, simulate)
	if e != nil || len(none.Funding) != 1 || !strings.Contains(none.Text, "支出はありません") {
		t.Fatal(e, none.Text)
	}
	n := int64(-20000)
	s.Facts = append(s.Facts, consult.Fact{ID: "hidden-id", Category: "hidden-name", Confidence: "unknown", Date: "2032-09-14", Yen: &n})
	for _, tc := range []struct {
		question string
		total    int64
		excluded int
	}{{question, 10700, 0}, {"確認待ちの支出を含めて見込み入金も除くと副業はいくら必要？", 415700, 5}} {
		r, e := s.Discuss(t.Context(), tc.question, func(ctx context.Context, turn consult.Turn) (string, error) {
			for _, entry := range turn.History {
				if strings.Contains(entry.Result, "hidden-") {
					t.Fatal("明細を送信")
				}
			}
			return simulate(ctx, turn)
		})
		if e != nil || len(r.Funding) != 1 || len(r.Proposals) != 0 || len(r.Sources) != 1 || !strings.Contains(r.Sources[0].Detail, "20000円") {
			t.Fatal(e, r.Text, r.Sources)
		}
		f := r.Funding[0]
		if !f.IncludeAwaitingExpenses || f.SeparatePendingCards || f.PendingAmount != 20000 || f.PendingCount != 1 || f.Proposed.Total != tc.total || f.ExcludedCount != tc.excluded || f.Current.Total != 5200 {
			t.Fatal(f.PendingCount, f.Proposed.Total, f.ExcludedCount)
		}
		if tc.excluded == 0 && (!strings.Contains(r.Text, "2032-09-14") || !strings.Contains(r.Text, "5500円") || !strings.Contains(r.Text, "2032-04-10までに800円")) {
			t.Fatal(r.Text)
		}
	}
}
