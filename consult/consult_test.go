package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func yen(n int64) *int64 { return &n }
func fixture() Snapshot {
	return Snapshot{
		Version: "v1", Start: "2032-02-13", End: "2032-02-16", Anchor: 15, Opening: 100,
		Facts: []Fact{
			{ID: "a", Category: "rent", Date: "2032-02-13", Yen: yen(-60), Confidence: "confirmed"},
			{ID: "b", Category: "salary", Date: "", Yen: yen(200), Confidence: "unknown"},
			{ID: "c", Category: "bill", Date: "2032-02-16", Yen: nil, Confidence: "unknown"},
		},
		Budgets: []Budget{
			{"f", "food", "2032-02-10", "2032-02-16", 35, 5, "daily", ""},
			{"s", "social", "2032-02-13", "2032-02-14", 25, 0, "dated", "2032-02-15"},
			{"u", "misc", "2032-02-15", "2032-02-16", 50, 12, "unknown", ""},
		},
	}
}

func TestCompare(t *testing.T) {
	s := fixture()
	r, e := s.Compare([]Change{{"s", yen(10)}})
	if e != nil {
		t.Fatal(e)
	}
	if r.Required.Days[3].Closing != 40 || len(r.Required.Excluded) != 2 {
		t.Fatal(r.Required)
	}
	for i, n := range []int64{32, 24, -8, -15} {
		if r.Current.Forecast.Days[i].Closing != n {
			t.Fatal(r.Current)
		}
	}
	if r.Current.Forecast.Periods[1].Additional != 15 || r.Proposed.Forecast.Periods[1].Additional != 0 || r.Proposed.Forecast.Days[3].Closing != 0 || r.Current.Undated["u"] != 38 {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(s, fixture()) {
		t.Fatal("試算が保存値を変更しました")
	}
}

func TestEdgeCases(t *testing.T) {
	s := fixture()
	s.Budgets[0].Spent = 50
	s.Budgets[1].Payment = "2032-03-01"
	r, err := s.Compare(nil)
	if err != nil || r.Current.Forecast.Days[3].Closing != 40 || len(r.Current.Forecast.Excluded) != 3 {
		t.Fatal(r, err)
	}
	for _, changes := range [][]Change{{{"f", yen(1)}}, {{"f", nil}}, {{"s", yen(-1)}}, {{"x", yen(0)}}, {{"u", yen(15)}, {"u", yen(20)}}} {
		if _, err := s.Compare(changes); !errors.Is(err, ErrChange) {
			t.Error(changes, err)
		}
	}
}

func request(h http.Handler, op, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/"+op, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, req)
	return w
}
func TestConversation(t *testing.T) {
	s := fixture()
	h := Handler(func(*http.Request) (Snapshot, error) { return s, nil })
	w := request(h, "consult/query", `{"Kind":"budgets","Category":"social","Start":"2032-02-13","End":"2032-02-14"}`)
	var sel Selection
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &sel) != nil || len(sel.Budgets) != 1 || sel.Budgets[0].ID != "s" || sel.Facts != nil {
		t.Fatal(w)
	}
	w = request(h, "consult/query", `{"Kind":"facts","Category":"salary","Start":"2032-02-13","End":"2032-02-16"}`)
	var other Selection
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &other) != nil || len(other.Facts) != 1 || other.Facts[0].Confidence != "unknown" || other.Budgets != nil {
		t.Fatal(w)
	}
	for _, n := range []int64{5, 10, 15} {
		b, _ := json.Marshal(Preview{sel.Version, []Change{{sel.Budgets[0].ID, &n}}})
		w = request(h, "consult/preview", string(b))
		var c Comparison
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.Proposed.Forecast.Days[3].Closing != 10-n || c.Current.Forecast.Days[3].Closing != -15 {
			t.Fatal(w)
		}
	}
	if !reflect.DeepEqual(s, fixture()) {
		t.Fatal("元の予算が変わりました")
	}
}

func TestBoundaries(t *testing.T) {
	h := Handler(func(*http.Request) (Snapshot, error) { return fixture(), nil })
	for _, tc := range []struct {
		op, body string
		code     int
	}{
		{"confirm", "{}", 404},
		{"consult/query", `{"Kind":"facts","Start":"2032-02-12","End":"2032-02-16"}`, 400},
		{"consult/preview", `{"Version":"old"}`, 409},
		{"consult/preview", `{"Version":"v1","Owner":"other"}`, 400},
		{"consult/preview", `{"Version":"v1","UI":"change"}`, 400},
		{"consult/preview", `{"Version":"v1","Changes":[{"ID":"s"}]}`, 422},
		{"consult/preview", `{"Version":"v1"}{}`, 400},
		{"consult/preview", strings.Repeat(" ", 32769) + `{"Version":"v1"}`, 400},
	} {
		if w := request(h, tc.op, tc.body); w.Code != tc.code {
			t.Error(tc.op, tc.code, w.Code)
		}
	}
	for _, tc := range []struct {
		err  error
		code int
	}{{ErrUnauthorized, 401}, {errors.New("private"), 503}} {
		h := Handler(func(*http.Request) (Snapshot, error) { return fixture(), tc.err })
		if w := request(h, "consult/preview", `{"Version":"v1"}`); w.Code != tc.code || w.Body.Len() != 0 {
			t.Fatal(w)
		}
	}
}

func TestPendingAndSettled(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "p", Category: "other", Date: s.Start, Yen: yen(500), Confidence: "unknown"})
	s.Budgets[1].Start = "2032-02-01"
	s.Budgets[1].Payment = "2032-02-12"
	r, err := s.Compare(nil)
	if err != nil || r.Current.Forecast.Excluded["fact/p"] != "確認待ち" || r.Current.Forecast.Days[3].Closing != 10 {
		t.Fatal(r, err)
	}
	if _, err = s.Compare([]Change{{"s", yen(30)}}); !errors.Is(err, ErrChange) {
		t.Fatal(err)
	}
}
