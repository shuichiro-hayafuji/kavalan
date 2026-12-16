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
		v := in.Input
		start, e := in.Monday()
		if e != nil {
			w.WriteHeader(422)
			return
		}
		var out application.ChoiceView
		switch r.URL.Path {
		case "/v1/week/rule", "/v1/week/choices", "/v1/week/categories":
			c, err := q.Choices()
			if err != nil {
				w.WriteHeader(503)
				return
			}
			out.Revision = c.Revision
			switch r.URL.Path {
			case "/v1/week/rule":
				e = q.UpdateWeekRule(in.Revision, v.Title, in.Rule)
			case "/v1/week/choices":
				out = in.History(c)
			case "/v1/week/categories":
				e = b.WithActivityBudgets(func(_ string, budget func(string) map[string]int64) error {
					out.Categories = application.Categories(start, budget)
					return nil
				})
			}
		case "/v1/week/propose", "/v1/week/choose":
			out, e = decisions(b, q).Evaluate(in, r.URL.Path == "/v1/week/choose")
		default:
			w.WriteHeader(404)
			return
		}
		if e != nil {
			if errors.Is(e, msgraph.ErrJournal) {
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

// 前提の版と対象週の予定を照合する。予定名や版そのものを回答には載せない。
