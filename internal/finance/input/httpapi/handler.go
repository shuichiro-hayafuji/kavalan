package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
)

type Extract func(context.Context, []string) (string, error)

func Lines(b *consult.Book, extract Extract) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var body struct{ Text string }
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		batch, e := input.Split(body.Text)
		if e != nil {
			w.WriteHeader(422)
			return
		}
		s := b.Snapshot()
		var items []*input.Fields
		if extract != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
			defer cancel()
			raw, e := extract(ctx, batch.Lines())
			switch {
			case errors.Is(e, consult.ErrUnauthorized):
				w.WriteHeader(401)
				return
			case errors.Is(e, consult.ErrQuota):
				w.WriteHeader(429)
				return
			case e != nil || ctx.Err() != nil:
				w.WriteHeader(502)
				return
			}
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if len(raw) > 32768 || decoder.Decode(&items) != nil || decoder.Decode(new(any)) != io.EOF || items == nil {
				w.WriteHeader(502)
				return
			}
		}
		result, e := s.Candidates(batch, items)
		if e != nil {
			w.WriteHeader(502)
			return
		}
		if b.Snapshot().Version != s.Version {
			w.WriteHeader(409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

type Explanation struct{ Text, Target, Version string }

func Suggest(b *consult.Book) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var in Explanation
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		s := b.Snapshot()
		if (in.Target != "" || in.Version != "") && in.Version != s.Version {
			w.WriteHeader(409)
			return
		}
		intent, err := input.Parse(in.Text, s.Window())
		if err != nil {
			w.WriteHeader(422)
			return
		}
		out, err := s.Suggest(intent, in.Target)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}
