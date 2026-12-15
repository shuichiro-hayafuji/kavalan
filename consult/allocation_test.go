package consult

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestAllocation(t *testing.T) {
	s := stopRoomSample(t)
	s.Opening = 41
	s.Facts = nil
	s.Budgets[1].Spent = 4
	before := clone(s)
	var th Thread
	ask := func(q string, parts ...string) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), s, th.revision, q, nil)
		if e != nil || !r.LocalPreview || len(r.Proposals)+len(r.Rooms) != 0 || r.roomID != "" || len(r.Sources) != 1 {
			t.Fatal(e, r)
		}
		for _, p := range parts {
			if !strings.Contains(r.Text, p) {
				t.Fatal(p, r.Text)
			}
		}
		return r
	}
	r := ask("食費を維持して日用品と交際費にいくら使える？", "食費の残り31円", "日用品はあと6円", "交際費はあと2円", "累計13円")
	ask(r.SpendingChoices[0], "交際費はあと8円", "日用品はあと0円")
	if !reflect.DeepEqual(before, s) || strings.Contains(strings.Join(th.previous, ""), "円") {
		t.Fatal(th.previous)
	}
	if _, e := th.Discuss(t.Context(), s, 1, "日用品を優先して配分", nil); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	s.Budgets[1].Spent = 13
	r, e := s.Discuss(t.Context(), "日用品と交際費の配分は？", nil)
	if e != nil || !strings.Contains(r.Text, "日用品はあと0円") || !strings.Contains(r.Text, "交際費はあと8円") {
		t.Fatal(e, r.Text)
	}
}

func TestAllocationTiming(t *testing.T) {
	s := stopRoomSample(t)
	s.Opening = 4
	s.Facts = []Fact{{ID: "pay", Category: "入金", Yen: yen(50), Date: "2031-12-17", Confidence: "estimated"}}
	s.Budgets[1].Payment = s.Start
	s.Budgets[2].Payment = "2031-12-17"
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "日用品と交際費の配分は？", nil)
	if e != nil || !strings.Contains(r.Text, "日用品はあと2円") || !strings.Contains(r.Text, "交際費はあと15円") || !strings.Contains(r.Text, "出金が先だと16円不足") {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 1, stopExclude, nil)
	if e != nil || !strings.Contains(r.Text, "2031-12-19までに1円") || !strings.Contains(r.Text, "累計29円") || !slices.Contains(r.SpendingChoices, stopInclude) {
		t.Fatal(r.Text, e)
	}
}

func TestAllocationStop(t *testing.T) {
	s := stopRoomSample(t)
	s.Opening -= 5
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "動画とAudio 2を今月末で解約したら？", nil)
	if e != nil || !slices.Contains(r.SpendingChoices, "解約後の日用品と交際費の配分は？") {
		t.Fatal(e, r)
	}
	r, e = th.Discuss(t.Context(), s, 1, "解約後の日用品と交際費の配分は？", nil)
	if e != nil || !strings.Contains(r.Text, "交際費はあと12円") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 2, stopExclude, nil)
	if e != nil || !strings.Contains(r.Text, "日用品はあと2円") || !strings.Contains(r.Text, "交際費はあと0円") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 3, "交際費を優先して配分", nil)
	if e != nil || !strings.Contains(r.Text, "交際費はあと2円") || strings.Contains(strings.Join(th.previous, ""), "動画") {
		t.Fatal(e, r.Text, th.previous)
	}
}

func TestAllocationStep(t *testing.T) {
	s := stopRoomSample(t)
	step := `{"Allocation":{"Version":"v","Priority":"交際費"}}`
	stop := `{"Query":{"Kind":"recurring_stop","Start":"2031-12-31","End":"2032-04-14","Category":"動画"}}`
	r, e := s.Discuss(t.Context(), "配分", cardSteps(t, stop, step))
	if e != nil || len(r.Sources) != 2 || !strings.Contains(r.Text, "交際費はあと9円") {
		t.Fatal(e, r.Text)
	}
	for _, bad := range []string{strings.Replace(step, "交際費", "趣味", 1), strings.Replace(step, "v", "old", 1), strings.Replace(step, "Priority", "Save", 1), strings.Replace(step, "Priority", "Start", 1), strings.Replace(step, "{", "{\"Answer\":\"ok\",", 1)} {
		if _, e := s.Discuss(t.Context(), "配分", cardSteps(t, bad)); e == nil {
			t.Fatal(bad)
		}
	}
	s.Budgets[1].Mode = "unknown"
	r, e = s.Discuss(t.Context(), "配分", cardSteps(t, step))
	if e != nil || !strings.Contains(r.Text, "支払日を確認") {
		t.Fatal(e, r.Text)
	}
	s.Budgets = s.Budgets[1:]
	r, e = s.Discuss(t.Context(), "配分", cardSteps(t, step))
	if e != nil || !strings.Contains(r.Text, "食費の予算が見つかりません") {
		t.Fatal(e, r.Text)
	}
}

func TestAllocationNextPeriod(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	for _, b := range s.Budgets[1:3] {
		b.ID += "2"
		b.Start, b.End, b.Payment = s.Budgets[3].Start, s.Budgets[3].End, s.Budgets[3].Start
		s.Budgets = append(s.Budgets, b)
	}
	var th Thread
	for i, q := range []string{"日用品と交際費の配分は？", "交際費を優先して配分", "2032-01-15の日用品と交際費の配分は？"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, nil)
		if e != nil {
			t.Fatal(e)
		}
		if i == 2 && (!strings.Contains(r.Text, "対象期間より前") || !strings.Contains(r.Text, "交際費を優先") || !slices.Contains(r.SpendingChoices, s.Start+"の日用品と交際費の配分は？")) {
			t.Fatal(r)
		}
	}
}
