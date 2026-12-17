package weekly

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

func ChoiceHandler(b *consult.Book, q *msgraph.Queue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in application.ChoiceInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		service := decisions(b, q)
		var out application.ChoiceView
		var e error
		switch r.URL.Path {
		case "/v1/week/rule":
			out, e = service.ReviseRule(in)
		case "/v1/week/choices":
			out, e = service.History(in)
		case "/v1/week/categories":
			out, e = service.Categories(in)
		case "/v1/week/propose", "/v1/week/choose":
			out, e = service.Evaluate(in, r.URL.Path == "/v1/week/choose")
		default:
			w.WriteHeader(404)
			return
		}
		if e != nil {
			if errors.Is(e, msgraph.ErrJournal) || errors.Is(e, application.ErrUnavailable) {
				w.WriteHeader(503)
			} else if e == msgraph.ErrConflict || e == application.ErrChoiceChanged {
				w.WriteHeader(409)
			} else {
				w.WriteHeader(422)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}
