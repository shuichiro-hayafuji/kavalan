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
