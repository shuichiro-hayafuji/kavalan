package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestStopResume(t *testing.T) {
	s := stopRoomSample(t)
	st := &questionStore{version: s.Version}
	th := &Thread{id: "one", sessions: st}
	ask := budgetAsker(t, s)
	ask(th, 0, "動画とAudio 2を今月末で解約したら？", nil)
	ask(th, 1, "解約後の日用品の上限は？", nil)
	ask(th, 2, stopExclude, nil)
	var state sessionState
	if json.Unmarshal(st.data, &state) != nil || state.Stop == nil || !state.Stop.Exclude || strings.Contains(strings.Join(state.History, ""), "Audio 2") || strings.Contains(string(st.data), "FirstSaving") {
		t.Fatal("保存範囲")
	}
	restore := func() *Thread {
		b := &Book{state: s, sessions: st, threads: map[string]*Thread{}}
		r, e := b.restoreThread("one")
		if e != nil {
			t.Fatal(e)
		}
		r.sessions = nil
		return r
	}
	th.sessions = nil
	want := ask(th, 3, stopInclude, nil)
	got := ask(restore(), 3, stopInclude, nil)
	if len(got.Rooms) != 1 || !reflect.DeepEqual(got.Rooms, want.Rooms) || got.Text != want.Text || len(got.Proposals) != 0 {
		t.Fatal(got.Text)
	}
	separate := restore()
	ask(separate, 3, "別の相談です。新しい話題", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.Previous) != 0 {
			t.Fatal("別相談への混入")
		}
		return `{"Answer":"別の話題です"}`, nil
	})
	if separate.stopView != nil {
		t.Fatal("未採用の解約を引き継いでいます")
	}
	for _, invalid := range []stopQuestionState{{Names: []string{"動画"}, Cutoff: s.End}, {Names: []string{"不明"}, Cutoff: s.Start}, {Names: []string{"動画"}, Cutoff: s.Start, Category: "不明"}, {Names: []string{"動画"}, Cutoff: s.Start, Category: "食費", Start: "invalid"}} {
		if _, err := invalid.restore(s, nil); err != ErrRecovery {
			t.Fatal(invalid, err)
		}
	}
}
