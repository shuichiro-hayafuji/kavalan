package consult

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

// Load は認証済みの接続から本人を特定する。本文から本人IDを取得しない。
type Load func(*http.Request) (Snapshot, error)

var ErrUnauthorized = errors.New("認証が必要です")

type Query struct {
	Kind, Start, End, Category string
}
type Selection struct {
	Version, Start, End string
	Facts               []Fact
	Budgets             []Budget
}
type Preview struct {
	Version string
	Changes []Change
}

func (s Snapshot) Select(q Query) (Selection, error) {
	if _, _, err := dates(q.Start, q.End); err != nil || q.Start < s.Start || q.End > s.End {
		return Selection{}, errors.New("照会期間が不正です")
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	match := func(category string) bool { return q.Category == "" || category == q.Category }
	switch q.Kind {
	case "facts":
		r.Facts = []Fact{}
		for _, f := range s.Facts {
			if match(f.Category) && (f.Date == "" || (f.Date >= q.Start && f.Date <= q.End)) {
				r.Facts = append(r.Facts, f)
			}
		}
	case "budgets":
		r.Budgets = []Budget{}
		for _, b := range s.Budgets {
			if match(b.Category) && b.Start <= q.End && b.End >= q.Start {
				r.Budgets = append(r.Budgets, b)
			}
		}
	default:
		return Selection{}, errors.New("照会種別が不正です")
	}
	return r, nil
}

// Handler は照会と試算の2操作のみを公開する。
func Handler(load Load) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		query := r.URL.Path == "/v1/consult/query"
		if !query && r.URL.Path != "/v1/consult/preview" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(405)
			return
		}
		if load == nil {
			w.WriteHeader(503)
			return
		}
		s, err := load(r)
		if errors.Is(err, ErrUnauthorized) {
			w.WriteHeader(401)
			return
		}
		if err != nil || s.Version == "" {
			w.WriteHeader(503)
			return
		}
		if m, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); m != "application/json" {
			w.WriteHeader(415)
			return
		}
		if r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		dec.DisallowUnknownFields()
		var q Query
		var p Preview
		var input any = &p
		if query {
			input = &q
		}
		if dec.Decode(input) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		var result any
		if query {
			result, err = s.Select(q)
			if err != nil {
				w.WriteHeader(400)
				return
			}
		} else {
			if p.Version == "" {
				w.WriteHeader(400)
				return
			}
			if p.Version != s.Version {
				w.WriteHeader(409)
				return
			}
			result, err = s.Compare(p.Changes)
			if errors.Is(err, ErrChange) {
				w.WriteHeader(422)
				return
			}
			if err != nil {
				w.WriteHeader(503)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}
