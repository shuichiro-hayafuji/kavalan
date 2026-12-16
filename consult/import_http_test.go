package consult

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestFactAPI(t *testing.T) {
	b := testBook(t)
	allowed := false
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write && !allowed {
			return nil, ErrUnauthorized
		}
		return b, nil
	}, nil)
	send := func(op string, v any, code int, out any) {
		t.Helper()
		data, _ := json.Marshal(v)
		w := request(h, "facts/"+op, string(data))
		if w.Code != code || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatal(op, w)
		}
	}
	send("review", batch(), 401, nil)
	allowed = true
	var r Review
	send("review", batch(), 200, &r)
	if r.ID == "" || r.After.Forecast.Days[0].Closing != 32 {
		t.Fatal(r)
	}
	send("discard", discardRequest{r.ID}, 200, nil)
	send("confirm", ConfirmImport{r.ID, "v1", "first"}, 422, nil)
	if !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal("破棄後に変更が残っています")
	}
	fixed := batch()
	fixed.Rows[1].Fact.Yen = yen(-12)
	send("review", fixed, 200, &r)
	confirm := ConfirmImport{r.ID, "v1", "second"}
	send("confirm", map[string]string{"ID": r.ID, "Yen": "500"}, 400, nil)
	allowed = false
	send("confirm", confirm, 401, nil)
	allowed = true
	var result Imported
	send("confirm", confirm, 200, &result)
	if result.Count != 2 || result.Current.Forecast.Days[3].Closing != -27 {
		t.Fatal(result)
	}
	send("review", batch(), 409, nil)
	send("confirm", confirm, 200, &result)
	q := request(h, "consult/query", `{"Kind":"facts","Start":"2032-02-13","End":"2032-02-16"}`)
	if q.Code != 200 || strings.Contains(q.Body.String(), "口座履歴") {
		t.Fatal(q)
	}
}
