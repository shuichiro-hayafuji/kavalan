package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type questionStore struct {
	SessionStore
	version string
	turn    uint64
	data    []byte
}

func (st *questionStore) SaveSession(_ context.Context, _, v string, turn uint64, data []byte) (time.Time, error) {
	st.version, st.turn, st.data = v, turn, data
	return time.Now().Add(time.Hour), nil
}
func (st *questionStore) LoadSession(_ context.Context, _, v string) (uint64, time.Time, []byte, error) {
	if st.version != v {
		return 0, time.Time{}, nil, nil
	}
	return st.turn, time.Now().Add(time.Hour), st.data, nil
}
func (st *questionStore) SessionCurrent(_ context.Context, _, v string, turn uint64) (bool, error) {
	return st.version == v && st.turn == turn, nil
}

func budgetAsker(t *testing.T, s Snapshot) func(*Thread, uint64, string, Next) Reply {
	return func(th *Thread, turn uint64, q string, next Next) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), s, turn, q, next)
		if e != nil {
			t.Fatal(q, e)
		}
		return r
	}
}

func TestBudgetFundingResume(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 340, Facts: []Fact{{ID: "pay", Category: "手当", Date: "2032-04-17", Yen: yen(80), Confidence: "estimated"}}}
	th := &Thread{id: "one"}
	ask := budgetAsker(t, s)
	ask(th, 0, "3費目", budgetGroup)
	r := ask(th, 1, "この案で見込み入金を除いて、副業の最短入金日は4月25日", nil)
	if len(r.Funding) != 1 || !r.Funding[0].ExcludeEstimatedIncome {
		t.Fatal(r.Text)
	}
	st := &questionStore{version: s.Version, turn: 2}
	th.sessions = st
	hold := ask(th, 2, "食費を維持して、60円なら？", nil)
	if !strings.Contains(hold.Text, "費目") {
		t.Fatal(hold.Text)
	}
	var state sessionState
	if json.Unmarshal(st.data, &state) != nil || state.BudgetQuestion == nil {
		t.Fatal("確認中の条件を保存できません")
	}
	for _, raw := range state.History {
		var h historyItem
		if json.Unmarshal([]byte(raw), &h) != nil || len(h.Alternatives) > 0 || h.Daily != nil || h.Card != nil {
			t.Fatal("採用候補を保存")
		}
	}
	restore := func(v string) (*Thread, error) {
		copy := s
		copy.Version = v
		b, err := NewBook(copy)
		if err != nil {
			t.Fatal(err)
		}
		b.sessions = st
		return b.restoreThread("one")
	}
	if _, e := restore("other"); e != ErrUnauthorized {
		t.Fatal("旧版", e)
	}
	again, e := restore(s.Version)
	if e != nil {
		t.Fatal(e)
	}
	other, e := restore(s.Version)
	if e != nil {
		t.Fatal(e)
	}
	th.sessions = nil
	other.sessions = nil
	separate := ask(other, 3, "別の相談です。交際費です", func(_ context.Context, tur Turn) (string, error) {
		if len(tur.Previous) != 0 {
			t.Fatal("別件への引き継ぎ")
		}
		return `{"Answer":"別件です"}`, nil
	})
	if len(separate.Proposals) != 0 || other.pendingFunding != nil || other.newWait != nil {
		t.Fatal(separate.Text)
	}
	want := ask(th, 3, "交際費です", nil)
	got := ask(again, 3, "交際費です", nil)
	if len(got.Proposals) != 1 || len(got.Funding) != 1 || got.Funding[0].AvailableFrom != "2032-04-25" || !got.Funding[0].ExcludeEstimatedIncome || got.Funding[0].Proposed.Total != 70 || !reflect.DeepEqual(got.Funding, want.Funding) || !reflect.DeepEqual(got.Proposals, want.Proposals) || got.Text != want.Text {
		t.Fatal(got.Text, want.Text)
	}
}
func TestBudgetIncomeTimingResume(t *testing.T) {
	for _, question := range []string{"この案で4月17日の手当を5月14日に延期", "この案で4月17日の手当が入らなかったら"} {
		t.Run(question, func(t *testing.T) {
			s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 340, Facts: []Fact{{ID: "pay", Category: "手当", Date: "2032-04-17", Yen: yen(80), Confidence: "estimated"}, {ID: "other", Category: "その他", Date: "2032-04-18", Yen: yen(5), Confidence: "estimated"}}}
			original := clone(s)
			th := &Thread{id: "one"}
			ask := budgetAsker(t, s)
			ask(th, 0, "3費目", budgetGroup)
			r := ask(th, 1, question, nil)
			if len(r.Funding) != 1 || len(r.Funding[0].Delays) != 1 {
				t.Fatal(r.Text)
			}
			st := &questionStore{version: s.Version, turn: 2}
			th.sessions = st
			hold := ask(th, 2, "食費を維持して、60円なら？", nil)
			if !strings.Contains(hold.Text, "費目") {
				t.Fatal(hold.Text)
			}
			b, e := NewBook(s)
			if e != nil {
				t.Fatal(e)
			}
			b.sessions = st
			again, e := b.restoreThread("one")
			if e != nil {
				t.Fatal(e)
			}
			th.sessions = nil
			want := ask(th, 3, "交際費です", nil)
			got := ask(again, 3, "交際費です", nil)
			if len(got.Funding) != 1 || len(got.Funding[0].Delays) != 1 || got.Funding[0].Delays[0].FactID != "pay" || got.Funding[0].Proposed.Total == 0 || !reflect.DeepEqual(got.Funding, want.Funding) || got.Text != want.Text {
				t.Fatal(got.Text, want.Text)
			}
			if !reflect.DeepEqual(s.Facts, original.Facts) || !reflect.DeepEqual(b.Snapshot().Facts, original.Facts) {
				t.Fatal("入金予定が変わった")
			}
		})
	}
}

func TestInvalidStoredTiming(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 340, Facts: []Fact{{ID: "pay", Category: "手当", Date: "2032-04-17", Yen: yen(80), Confidence: "estimated"}}}
	d := IncomeDelay{FactID: "pay", Date: s.End}
	q := budgetQuestion{Rows: []NewBudgetRow{{Category: "食費", Start: s.Start, Mode: "rate", Yen: yen(10)}}, Amount: 5}
	for _, f := range []budgetFunding{
		{Delays: []IncomeDelay{d, d}},
		{Delays: []IncomeDelay{d}, ExcludeEstimatedIncome: true},
		{Delays: []IncomeDelay{{FactID: "missing", Exclude: true}}},
		{Delays: []IncomeDelay{{FactID: "pay", Date: s.Start}}},
		{Delays: []IncomeDelay{{FactID: "pay", Date: s.End, Exclude: true}}},
	} {
		q.Funding = &f
		if _, e := q.restore(s); e != ErrRecovery {
			t.Fatal(f, e)
		}
	}
}
