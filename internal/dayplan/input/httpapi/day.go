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
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/input"
)

type Extract func(context.Context, []string) (string, error)

func Day(extract Extract) http.HandlerFunc {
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
		lines := strings.Split(strings.TrimSpace(body.Text), "\n")
		if len(lines) > 24 || utf8.RuneCountInString(body.Text) > 1500 {
			w.WriteHeader(422)
			return
		}
		for i, line := range lines {
			lines[i] = strings.TrimSpace(line)
			if lines[i] == "" || utf8.RuneCountInString(lines[i]) > 400 {
				w.WriteHeader(422)
				return
			}
		}
		var q input.DayQuotes
		if extract == nil {
			q = input.LocalDay(lines)
		} else {
			if !readModelFields(w, r, extract, lines, &q) {
				return
			}
		}
		v, ok := input.ValidateDay(lines, q)
		if !ok {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
}

func readModelFields(w http.ResponseWriter, r *http.Request, extract Extract, lines []string, dst any) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	raw, e := extract(ctx, lines)
	switch {
	case errors.Is(e, consult.ErrUnauthorized):
		w.WriteHeader(401)
		return false
	case errors.Is(e, consult.ErrQuota):
		w.WriteHeader(429)
		return false
	case e != nil || ctx.Err() != nil:
		w.WriteHeader(502)
		return false
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 32768 || decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(502)
		return false
	}
	return true
}
