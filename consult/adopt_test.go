package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func twoOptions(_ context.Context, t Turn) (string, error) {
	switch len(t.History) {
	case 0:
		return `{"Preview":{"Version":"v1","Changes":[{"ID":"s","Limit":12}]}}`, nil
	case 1:
		return `{"Preview":{"Version":"v1","Changes":[{"ID":"s","Limit":10},{"ID":"u","Limit":40}]}}`, nil
	default:
		return `{"Answer":"どちらの案にしますか？"}`, nil
	}
}

func appFixture(t *testing.T) (*Book, http.Handler, Choice) {
	t.Helper()
	initial := fixture()
	b, e := NewBook(initial)
	if e != nil {
		t.Fatal(e)
	}
	initial.Budgets[0].Limit = 900
	*initial.Facts[0].Yen = 0
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, twoOptions)
	res := request(h, "threads", "{}")
	var id struct{ ThreadID string }
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &id) != nil || id.ThreadID == "" {
		t.Fatal(res)
	}
	res = request(h, "consult/chat", `{"Question":"2案を比較して","ThreadID":"`+id.ThreadID+`"}`)
	var reply Reply
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &reply) != nil || len(reply.Proposals) != 2 || !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal(res)
	}
	return b, h, Choice{id.ThreadID, reply.Version, "op", reply.Revision, 2}
}

func encodeChoice(c Choice) string { v, _ := json.Marshal(c); return string(v) }

func TestAdoptAndReplay(t *testing.T) {
	b, h, c := appFixture(t)
	w := request(h, "confirm", encodeChoice(c))
	var saved Adoption
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || len(saved.Differences) != 2 || saved.Version == c.Version || saved.Current.Forecast.Days[3].Closing != 0 || saved.Current.Undated["u"] != 28 {
		t.Fatal(w)
	}
	want := fixture()
	want.Version = saved.Version
	want.Budgets[1].Limit = 10
	want.Budgets[2].Limit = 40
	other := b.Snapshot()
	other.Budgets[0].Limit = 0
	*other.Facts[0].Yen = 99
	retry := request(h, "confirm", encodeChoice(c))
	if !reflect.DeepEqual(b.Snapshot(), want) || retry.Code != 200 || w.Body.String() != retry.Body.String() {
		t.Fatal(b.Snapshot(), retry)
	}
	c.Number = 1
	if request(h, "confirm", encodeChoice(c)).Code != 409 {
		t.Fatal("同じIDで別案を採用")
	}
	c.OperationID = "other"
	if request(h, "confirm", encodeChoice(c)).Code != 409 {
		t.Fatal("古い版を採用")
	}
}

func TestAdoptBoundaries(t *testing.T) {
	b, h, c := appFixture(t)
	denied := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			return nil, ErrUnauthorized
		}
		return b, nil
	}, twoOptions)
	if request(denied, "confirm", encodeChoice(c)).Code != 401 {
		t.Fatal("本人確認なし")
	}
	if request(h, "confirm", `{"Limit":0}`).Code != 400 {
		t.Fatal("差し替え")
	}
	for _, tc := range []struct {
		change func(*Choice)
		code   int
	}{
		{func(x *Choice) { x.Number = 3 }, 422},
		{func(x *Choice) { x.ThreadID = "other" }, 404},
		{func(x *Choice) { x.Revision++ }, 409},
		{func(x *Choice) { x.Version = "old" }, 409},
		{func(x *Choice) { x.OperationID = "" }, 422},
	} {
		copy := c
		tc.change(&copy)
		if w := request(h, "confirm", encodeChoice(copy)); w.Code != tc.code {
			t.Fatal(w)
		}
	}
	if !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal(b.Snapshot())
	}
}

func TestConcurrentAdoption(t *testing.T) {
	b, h, c := appFixture(t)
	done := make(chan int, 2)
	for i, id := range []string{"a", "b"} {
		option := c
		option.Number = i + 1
		option.OperationID = id
		go func() { done <- request(h, "confirm", encodeChoice(option)).Code }()
	}
	a, z := <-done, <-done
	if (a != 200 || z != 409) && (a != 409 || z != 200) {
		t.Fatal(a, z)
	}
	got := b.Snapshot()
	if got.Version == "v1" || !reflect.DeepEqual(got.Facts, fixture().Facts) {
		t.Fatal(got)
	}
}

func TestAmbiguousChoice(t *testing.T) {
	b, h, c := appFixture(t)
	raw := encodeChoice(c)
	for _, extra := range []string{`"Number":1`, `"number":1`, `"OperationID":"second"`, `"Changes":[]`} {
		if request(h, "confirm", raw[:len(raw)-1]+","+extra+"}").Code != 400 {
			t.Fatal(extra)
		}
	}
	if request(h, "threads", "null").Code != 400 || !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal(b.Snapshot())
	}
}

// 試算・保存・別の入出金の反映・復元後の再試行を同じ2案で検証する。
func TestSavedCoverageAcrossUpdates(t *testing.T) {
	for _, n := range []int{1, 2} {
		b, h, c := appFixture(t)
		c.Number = n
		backup := privateDir(t)
		b.journal = openTest(t, privateDir(t), backup).journal
		before := b.Snapshot()
		preview, err := before.Discuss(t.Context(), "2案を比較して", twoOptions)
		if err != nil {
			t.Fatal(err)
		}
		want := preview.Proposals[n-1].Result
		resp := request(h, "confirm", encodeChoice(c))
		var saved Adoption
		if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &saved) != nil {
			t.Fatal(resp.Code)
		}
		if !reflect.DeepEqual(saved.Current, want.Proposed) || saved.Coverage != want.Impact.Proposed || !reflect.DeepEqual(saved.Payments, want.Impact.Payments) || saved.EstimatedIncomes == nil || *saved.EstimatedIncomes != want.Impact.EstimatedIncomes || !reflect.DeepEqual(before.Facts, b.Snapshot().Facts) {
			t.Fatal(n, saved.Coverage)
		}
		if n == 1 && saved.Coverage != (Coverage{2, "2032-02-16"}) || n == 2 && saved.Coverage != (Coverage{}) {
			t.Fatal(n, saved.Coverage)
		}
		if _, err = b.Import(stageTest(t, b, -9, "later")); err != nil {
			t.Fatal(err)
		}
		latest := b.Snapshot()
		current, err := latest.Compare(nil)
		if err != nil || current.Impact.Current.Total != saved.Coverage.Total+9 {
			t.Fatal(err, current.Impact)
		}
		restored := openTest(t, privateDir(t), backup)
		for _, book := range []*Book{b, restored} {
			replay, err := book.Adopt(c)
			if err != nil || !reflect.DeepEqual(saved, replay) || !reflect.DeepEqual(latest, book.Snapshot()) {
				t.Fatal("retry", n, err)
			}
		}
		if count, err := records(backup); err != nil || count != 3 {
			t.Fatal(count, err)
		}
	}
}

func TestReplayLegacyReceipt(t *testing.T) {
	b, _, c := appFixture(t)
	c.Number = 1
	saved, err := b.Adopt(c)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(struct {
		Version     string
		Differences []Difference
		Current     Scenario
	}{saved.Version, saved.Differences, saved.Current})
	if err != nil {
		t.Fatal(err)
	}
	b.completed[c.OperationID] = receipt{c, data}
	replay, err := b.Adopt(c)
	if err != nil || replay.EstimatedIncomes != nil || replay.Unknown != nil || replay.WithoutIncome != nil || replay.Coverage != (Coverage{2, "2032-02-16"}) || !reflect.DeepEqual(saved.Current, replay.Current) {
		t.Fatal(err, replay.Coverage)
	}
}

func TestConcurrentReceiptRetry(t *testing.T) {
	b, h, c := appFixture(t)
	primary, backup := privateDir(t), privateDir(t)
	b.journal = openTest(t, primary, backup).journal
	type result struct {
		code int
		body string
	}
	done := make(chan result, 4)
	for range cap(done) {
		go func() {
			w := request(h, "confirm", encodeChoice(c))
			done <- result{w.Code, w.Body.String()}
		}()
	}
	first := <-done
	if first.code != 200 {
		t.Fatal(first.code)
	}
	for i := 1; i < cap(done); i++ {
		if r := <-done; r != first {
			t.Fatal("再試行で応答が変化", r.code)
		}
	}
	for _, dir := range []string{primary, backup} {
		if count, e := records(dir); e != nil || count != 2 {
			t.Fatal(count, e)
		}
	}
}

func TestAdoptedExclusionsKeepOriginalVersion(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "pay", Category: "手当", Date: s.Start, Yen: yen(8), Confidence: "estimated"}, Fact{ID: "due", Category: "見本出金", Date: s.End, Yen: yen(-4), Confidence: "unknown"})
	backup := privateDir(t)
	book, err := OpenLocalBook(privateDir(t), backup, s)
	if err != nil {
		t.Fatal(err)
	}
	id, err := book.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	thread, err := book.thread(id)
	if err != nil {
		t.Fatal(err)
	}
	r, err := thread.Discuss(t.Context(), book.Snapshot(), 0, "比較", twoOptions)
	if err != nil || len(r.Proposals) != 2 {
		t.Fatal(err)
	}
	preview := r.Proposals[0].Result.Impact
	if preview.Unknown != (RoomUnknown{Income: 1, Debit: 1, MissingAmount: 1, Undated: 1}) || preview.WithoutIncome == nil {
		t.Fatal(preview)
	}
	c := Choice{id, s.Version, "receipt", r.Revision, 1}
	saved, err := book.Adopt(c)
	if err != nil || saved.Unknown == nil || *saved.Unknown != preview.Unknown || saved.WithoutIncome == nil || *saved.WithoutIncome != preview.WithoutIncome.Proposed || saved.Coverage != preview.Proposed || saved.Coverage.Total == saved.WithoutIncome.Total {
		t.Fatal(saved, err)
	}
	query := Query{Kind: "room_unknown"}
	if _, err = book.Snapshot().evidenceRows(EvidenceRequest{Version: s.Version, Query: query}); err != ErrStale {
		t.Fatal(err)
	}
	rows, err := book.Snapshot().evidenceRows(EvidenceRequest{Version: saved.Version, Query: query})
	if err != nil || len(rows) != 3 {
		t.Fatal(err, rows)
	}
	in := Intake{Version: saved.Version, Rows: []Candidate{{Fact: Fact{ID: "extra", Category: "未確認", Date: "", Yen: nil, Confidence: "unknown"}, Evidence: Evidence{Source: "見本"}, Select: true}}}
	review, err := book.ReviewFacts(in)
	if err != nil || review.ID == "" {
		t.Fatal(err)
	}
	if _, err = book.Import(ConfirmImport{review.ID, review.Version, "new-fact"}); err != nil {
		t.Fatal(err)
	}
	restored := openTest(t, privateDir(t), backup)
	replay, err := restored.Adopt(c)
	if err != nil || !reflect.DeepEqual(saved, replay) {
		t.Fatal(err, replay)
	}
	current := restored.Snapshot()
	if _, err = current.evidenceRows(EvidenceRequest{Version: saved.Version, Query: query}); err != ErrStale {
		t.Fatal(err)
	}
	if n, _ := current.unknownCounts(); n != 4 {
		t.Fatal(n)
	}
}
