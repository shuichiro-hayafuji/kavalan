package consult

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func receiptImage(t *testing.T) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 18, 24))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func TestDayRecovery(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	const date = "2032-02-15"
	const prior = "2032-02-14"
	empty, e := b.Day(date)
	if e != nil || empty.Revision != 0 || empty.Grams != 0 || len(empty.Photos) != 0 {
		t.Fatal("empty")
	}
	weight := DayChange{Date: date, OperationID: "w", Grams: 63500}
	if _, e = b.SaveDay(weight); e != nil {
		t.Fatal(e)
	}
	// 家計の更新と写真の保存が交互に来ても復元できる。
	stageTest(t, b, -3, "budget")
	photo := receiptImage(t)
	request := DayChange{Date: date, OperationID: "p", Photo: photo, Revision: 1}
	if _, e = b.SaveDay(request); e != nil {
		t.Fatal(e)
	}
	moved := DayChange{Date: prior, OriginalDate: date, OperationID: "move", Grams: 63950, Revision: 2}
	if _, e = b.SaveDay(moved); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []DayChange{
		{Date: prior, Grams: 40000, Revision: 3, OperationID: "collision"},
		{Date: date, Grams: 35000, Revision: 2, OperationID: "stale"},
		{Date: date, Grams: 35000, Revision: 3, OperationID: "move"},
		{Date: date, Photo: photo, Revision: 3, OperationID: "repeat"},
		{Date: date, Photo: photo[:30], Revision: 3, OperationID: "partial"},
		{Date: date, Photo: []byte("<html>"), Revision: 3, OperationID: "invalid"},
		{Date: date, Photo: photo, Grams: 40000, Revision: 3, OperationID: "two"},
		{Date: "2032-02-30", Grams: 50000, Revision: 3, OperationID: "date"},
	} {
		if _, e = b.SaveDay(bad); e == nil {
			t.Fatal(bad.OperationID)
		}
	}
	rebuilt := openTest(t, privateDir(t), z)
	if !reflect.DeepEqual(rebuilt.Snapshot(), b.Snapshot()) {
		t.Fatal("ledger")
	}
	if v, e := rebuilt.SaveDay(request); e != nil || v != 2 {
		t.Fatal("retry", e)
	}
	d, _ := rebuilt.Day(date)
	w, _ := rebuilt.Day(prior)
	if d.Revision != 3 || w.Grams != 63950 || d.Grams != 0 || len(d.Photos) != 1 || d.Photos[0].ID != sum(photo) || !bytes.Equal(rebuilt.daily.originals[d.Photos[0].ID], photo) {
		t.Fatal("restore")
	}
}
func TestDayHTTP(t *testing.T) {
	b, other := testBook(t), testBook(t)
	h := App(func(r *http.Request, write bool) (*Book, error) {
		if write != (r.Method == "POST") {
			t.Error("scope")
		}
		switch r.Header.Get("X-Test-User") {
		case "owner":
			return b, nil
		case "other":
			return other, nil
		}
		return nil, ErrUnauthorized
	}, nil)
	visit := func(user, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/v1/day"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User", user)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %d want %d", path, w.Code, want)
		}
		return w
	}
	const date = "?date=2032-02-15"
	photo := receiptImage(t)
	key := "?photo=" + sum(photo)
	body, _ := json.Marshal(DayChange{Date: "2032-02-15", OperationID: "upload", Photo: photo})
	visit("", date, "", 401)
	visit("", "", string(body), 401)
	visit("owner", "", string(body), 200)
	visit("", key, "", 401)
	visit("other", key, "", 404)
	if !bytes.Equal(visit("owner", key, "", 200).Body.Bytes(), photo) {
		t.Fatal("bytes")
	}
	visit("owner", date+key, "", 422)
	visit("owner", date+"&photo=bad", "", 400)
	visit("owner", "", `{"Owner":"other"}`, 400)
	if _, e := b.SaveDay(DayChange{OperationID: "x", Date: "2032-02-15", Grams: 65000}); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}
