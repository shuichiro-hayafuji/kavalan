package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAllocationResume(t *testing.T) {
	for _, qs := range [][]string{
		{"日用品に3円確保", "4円なら？", releaseReserve, "交際費を優先して配分"},
		{"動画とAudio 2を今月末で解約したら？", stopExclude, "解約後の日用品に3円確保", "4円なら？", stopInclude, compareAllocation},
		{"交際費をあと6円確保", "2032-01-15の日用品と交際費の配分は？", "7円"},
	} {
		s := stopRoomSample(t)
		before := clone(s)
		st := &questionStore{version: s.Version}
		th := &Thread{id: "one", sessions: st}
		uninterrupted := &Thread{}
		ask := budgetAsker(t, s)
		restore := func() *Thread {
			b := &Book{state: s, sessions: st, threads: map[string]*Thread{}}
			r, e := b.restoreThread("one")
			if e != nil {
				t.Fatal(e)
			}
			if len(r.coverages) != 0 {
				t.Fatal("採用候補を復元")
			}
			return r
		}
		for i, q := range qs {
			want := ask(uninterrupted, uint64(i), q, nil)
			got := ask(th, uint64(i), q, nil)
			if got.Text != want.Text || !reflect.DeepEqual(got.allocation, want.allocation) || !reflect.DeepEqual(got.Proposals, want.Proposals) {
				t.Fatal(q, want.Text, got.Text)
			}
			var state sessionState
			if json.Unmarshal(st.data, &state) != nil || strings.Contains(string(st.data), "Differences") || strings.Contains(strings.Join(state.History, ""), "円") {
				t.Fatal("試算範囲")
			}
			th = restore()
		}
		if th.allocation == nil || !reflect.DeepEqual(s, before) {
			t.Fatal("配分の保存")
		}
		ask(th, uint64(len(qs)), "別の相談です。予定を確認", func(_ context.Context, turn Turn) (string, error) {
			if len(turn.Previous) > 0 {
				t.Fatal("混入")
			}
			return `{"Answer":"確認します"}`, nil
		})
		other := restore()
		if other.allocation != nil || other.stopView != nil {
			t.Fatal("別相談")
		}
	}
}

func TestInvalidAllocationResume(t *testing.T) {
	s := stopRoomSample(t)
	for _, q := range []AllocationRequest{
		{Version: "older"},
		{Version: s.Version, Start: "invalid"},
		{Version: s.Version, Priority: "食費"},
		{Version: s.Version, Reserve: yen(5)},
		{Version: s.Version, Priority: "日用品", Reserve: yen(-1)},
		{Version: s.Version, Priority: "交際費", Reserve: yen(1000000000)},
	} {
		raw, e := json.Marshal(sessionState{History: []string{`{"Question":"生活費の配分","Answer":"アプリ内で確認","LocalAllocation":true}`}, Allocation: &q})
		if e != nil {
			t.Fatal(e)
		}
		b := Book{state: s, sessions: &questionStore{version: s.Version, turn: 1, data: raw}, threads: map[string]*Thread{}}
		if _, err := b.restoreThread("one"); err != ErrRecovery {
			t.Fatal(q, err)
		}
	}
}
