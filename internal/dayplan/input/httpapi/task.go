package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/input"
)

func Task(extract Extract) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var body struct{ Text string }
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		line := strings.TrimSpace(body.Text)
		if line == "" || strings.ContainsAny(line, "\r\n\x00") || utf8.RuneCountInString(line) > 400 {
			w.WriteHeader(422)
			return
		}
		var q input.TaskQuote
		if extract == nil {
			q = input.LocalTask(line)
		} else if !readModelFields(w, r, extract, []string{line}, &q) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(input.CheckTask(line, q))
	}
}
