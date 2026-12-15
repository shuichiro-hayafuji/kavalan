package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func stopIncomeSample(t *testing.T) Snapshot {
	t.Helper()
	s := togetherSample(t)
	s.Opening = 0
	s.Facts = append(s.Facts,
		Fact{ID: "future", Category: "見込み", Yen: yen(20), Date: "2032-01-10", Confidence: "estimated"},
		Fact{ID: "fixed", Category: "確定", Yen: yen(4), Date: "2032-01-10", Confidence: "confirmed"},
		Fact{ID: "unknown", Category: "未定", Yen: yen(55), Date: "2032-01-11", Confidence: "unknown"},
		Fact{ID: "late", Category: "期間外", Yen: yen(99), Date: "2032-04-21", Confidence: "estimated"})
	return s
}

func TestStopIncomeSwitch(t *testing.T) {
	s := stopIncomeSample(t)
	old := clone(s)
	for _, tc := range []struct {
		question                     string
		included, excluded, deadline string
	}{
		{"動画を今月末で解約したら？", "必要な補填額6円", "必要な補填額26円", "2032-01-12までに8円"},
		{"動画とAudio 2を今月末でやめたら？", "必要な補填額0円", "必要な補填額8円", "2032-01-12までに8円"},
	} {
		var th Thread
		first, e := th.Discuss(t.Context(), s, 0, tc.question, nil)
		if e != nil || !slices.Contains(first.SpendingChoices, stopExclude) || !strings.Contains(first.Text, tc.included) {
			t.Fatal(e, first.Text)
		}
		without, e := th.Discuss(t.Context(), s, 1, stopExclude, nil)
		if e != nil || !without.LocalPreview || without.Version != s.Version || len(without.BudgetChecks) == 0 || !slices.Contains(without.SpendingChoices, stopInclude) || len(without.Proposals) != 0 || len(without.Sources) != 1 {
			t.Fatal(e, without)
		}
		for _, part := range []string{"2031-12-31まで利用", "2032-01-12の12円", "見込み入金1件を除外", "2032-01-12までに必要な累計が0円から8円", "必要な補填額62円", tc.excluded, tc.deadline} {
			if !strings.Contains(without.Text, part) {
				t.Fatal(part, without.Text)
			}
		}
		if strings.Contains(without.Text, "登録済みの見込みを含み") {
			t.Fatal(without.Text)
		}
		restored, e := th.Discuss(t.Context(), s, 2, stopInclude, nil)
		if e != nil || !strings.Contains(restored.Text, first.Text) || !slices.Contains(restored.SpendingChoices, stopExclude) {
			t.Fatal(restored.Text, e)
		}
		if !reflect.DeepEqual(s, old) || strings.Contains(strings.Join(th.previous, ""), "動画") {
			t.Fatal("保存または履歴に混入")
		}
		changed := s
		changed.Version = "new"
		if _, e = th.Discuss(t.Context(), changed, 3, stopExclude, nil); !errors.Is(e, ErrStale) {
			t.Fatal(e)
		}
		_, e = th.Discuss(t.Context(), s, 3, "別の相談", cardSteps(t, `{"Answer":"確認"}`))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = th.Discuss(t.Context(), s, 4, stopExclude, nil); !errors.Is(e, ErrStep) {
			t.Fatal(e)
		}
	}
}

func TestStopIncomeAI(t *testing.T) {
	s := stopIncomeSample(t)
	var th Thread
	reply, e := th.Discuss(t.Context(), s, 0, "動画とAudio 2の終了を1月末にしたい", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"StopTogether":{"Start":"2032-01-31","End":"2032-04-14","Categories":["動画","Audio 2"]}}`, nil
		}
		var a Selection
		if json.Unmarshal([]byte(turn.History[0].Result), &a) != nil || a.Stop.WithoutIncome == nil || a.Stop.WithoutIncome.Count != 1 || a.Stop.WithoutIncome.After.Funding != 26 || a.Stop.WithoutIncome.Before.Funding != 62 || strings.Contains(turn.History[0].Result, "Audio") {
			t.Fatal(turn.History)
		}
		return `{"Answer":"試算しました"}`, nil
	})
	if e != nil || !slices.Contains(reply.SpendingChoices, stopExclude) {
		t.Fatal(reply, e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "見込み入金なしなら？", nil)
	if e != nil || !strings.Contains(r.Text, "2032-01-31まで利用") || !strings.Contains(r.Text, "必要な補填額26円") || !strings.Contains(r.Text, "動画　2032-03-12") {
		t.Fatal(e, r.Text)
	}
}

func TestStopIncomeNone(t *testing.T) {
	s := stopSample(t)
	var th Thread
	first, e := th.Discuss(t.Context(), s, 0, "動画を今月末で解約したら？", nil)
	if e != nil || slices.Contains(first.SpendingChoices, stopExclude) {
		t.Fatal(first, e)
	}
	r, e := th.Discuss(t.Context(), s, 1, stopExclude, nil)
	if e != nil || !strings.Contains(r.Text, "除外できる見込み入金はありません") || !strings.Contains(r.Text, first.Text) {
		t.Fatal(r, e)
	}
}

func TestStopIncomeFollowPeriod(t *testing.T) {
	s := stopIncomeSample(t)
	var th Thread
	_, e := th.Discuss(t.Context(), s, 0, "動画を今月末で解約したら？", nil)
	if e != nil {
		t.Fatal(e)
	}
	_, e = th.Discuss(t.Context(), s, 1, "この期間でやめたら？", nil)
	if e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 2, stopExclude, nil)
	if e != nil || !strings.Contains(r.Text, "見込み入金を除いた場合\n動画を2032-01-14まで利用") {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 3, "その次の月は？", nil)
	if e != nil || !strings.Contains(r.Text, "2032-01-15〜2032-02-14") || r.stopView != nil {
		t.Fatal(r.Text, e)
	}
}

func TestStopIncomeSeveralQueries(t *testing.T) {
	s := stopIncomeSample(t)
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "動画の終了時期を比較", cardSteps(t,
		`{"Query":{"Kind":"recurring_stop","Category":"動画","Start":"2031-12-31","End":"2032-04-14"}}`,
		`{"Query":{"Kind":"recurring_stop","Category":"動画","Start":"2032-01-31","End":"2032-04-14"}}`, `{"Answer":"比較しました"}`))
	if e != nil || len(r.Sources) != 2 || slices.Contains(r.SpendingChoices, stopExclude) || r.stopView != nil {
		t.Fatal(r, e)
	}
}
