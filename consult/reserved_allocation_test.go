package consult

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestReserveExistingBudget(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	s.Opening = 41
	s.Budgets[1].Spent = 4
	before := clone(s)
	var th Thread
	ask := func(q string, parts ...string) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), s, th.revision, q, nil)
		if e != nil || !r.LocalPreview || len(r.Rooms)+len(r.Proposals) != 0 || r.roomID != "" {
			t.Fatal(e, r)
		}
		for _, part := range parts {
			if !strings.Contains(r.Text, part) {
				t.Fatal(part, r.Text)
			}
		}
		return r
	}
	r := ask("日用品に４円確保したら交際費はいくら？", "日用品にこれから4円", "使用済み4円、予算残6円", "交際費はあと4円", "指定額を確保して交際費の予算残", "累計11円")
	if !slices.Contains(r.SpendingChoices, releaseReserve) {
		t.Fatal(r)
	}
	ask("7円なら？", "予算残を1円超えます", "交際費はあと1円", "日末の不足はありません")
	ask("0", "日用品にこれから0円", "交際費はあと8円")
	ask("9円にして", "確保できる上限は8円", "交際費はあと0円", "2032-01-16までに1円", "累計1円", "累計16円")
	ask("交際費をあと6円確保して、日用品にいくら使える？", "交際費にこれから6円", "日用品はあと2円")
	ask("５，０００円", "交際費にこれから5000円", "日用品はあと0円", "累計4992円")
	ask(releaseReserve, "交際費はあと8円")
	ask("7円", "どちらに確保")
	if !reflect.DeepEqual(before, s) || strings.Contains(strings.Join(th.previous, ""), "円") {
		t.Fatal(th.previous)
	}
}

func TestReserveStopAndIncome(t *testing.T) {
	s := stopRoomSample(t)
	var th Thread
	for _, q := range []string{"動画とAudio 2を今月末で解約したら？", stopExclude, "解約後の日用品に3円確保", "4円なら？"} {
		r, e := th.Discuss(t.Context(), s, th.revision, q, nil)
		if e != nil {
			t.Fatal(e)
		}
		if th.revision == 4 && (!strings.Contains(r.Text, "交際費はあと3円") || !strings.Contains(r.Text, "見込み入金を除外") || !strings.Contains(r.Text, "動画、Audio 2")) {
			t.Fatal(r.Text)
		}
	}
	r, e := th.Discuss(t.Context(), s, th.revision, stopInclude, nil)
	if e != nil || !strings.Contains(r.Text, "日用品にこれから4円") || !strings.Contains(r.Text, "交際費はあと15円") {
		t.Fatal(e, r.Text)
	}
}

func TestReserveAllocationStep(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	step := `{"Allocation":{"Version":"v","Priority":"日用品","Reserve":3}}`
	r, e := s.Discuss(t.Context(), "日用品のために少し取っておく", cardSteps(t, step))
	if e != nil || !strings.Contains(r.Text, "交際費はあと12円") {
		t.Fatal(e, r.Text)
	}
	for _, bad := range []string{strings.Replace(step, "3", "-1", 1), strings.Replace(step, "3", "1000000000", 1), strings.Replace(step, "日用品", "", 1), strings.Replace(step, "3", "1.1", 1)} {
		if _, e := s.Discuss(t.Context(), "配分", cardSteps(t, bad)); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestReserveBeforeIncome(t *testing.T) {
	s := stopRoomSample(t)
	s.Opening = 4
	s.Facts = []Fact{{ID: "pay", Category: "入金", Yen: yen(50), Date: "2031-12-17", Confidence: "confirmed"}}
	s.Budgets[1].Payment = s.Start
	r, e := s.Discuss(t.Context(), "日用品に3円確保", nil)
	if e != nil || !strings.Contains(r.Text, "2031-12-16までに1円") || !strings.Contains(r.Text, "上限は2円") {
		t.Fatal(r.Text, e)
	}
}

func TestReserveNewPeriod(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	s.Opening = 75
	for _, b := range s.Budgets[1:3] {
		b.ID += "2"
		b.Start, b.End, b.Payment = s.Budgets[3].Start, s.Budgets[3].End, s.Budgets[3].Start
		s.Budgets = append(s.Budgets, b)
	}
	var th Thread
	for _, q := range []string{"日用品に6円確保", "2032-01-15の日用品と交際費の配分は？", "7円"} {
		r, e := th.Discuss(t.Context(), s, th.revision, q, nil)
		if e != nil {
			t.Fatal(e)
		}
		if th.revision == 3 && (!strings.Contains(r.Text, "2032-01-15〜2032-02-14") || !strings.Contains(r.Text, "交際費はあと10円")) {
			t.Fatal(r.Text)
		}
	}
}
