// Package weekly は両端末からの週次集計と振り返りの記録を受け付ける。
package weekly

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

type View = application.View

type ReadPlans func() ([]dayplan.RecordedDay, error)

func Handler(b *consult.Book, read ReadPlans) http.HandlerFunc {
	reader := application.Reader{Week: b.Week, Plans: read}
	save := func(start string, n application.Reflection) error {
		_, err := b.SaveDay(consult.DayChange{OperationID: n.OperationID, Revision: n.Revision, Date: start, Reflection: &n.Text})
		return err
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Date, Detail, OperationID string
			Revision                  int
			Reflection                *string
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		var out View
		var err error
		switch {
		case r.URL.Path == "/v1/week/review" && in.Reflection == nil:
			out, err = reader.Review(in.Date, in.Detail)
		case r.URL.Path == "/v1/week/reflection" && in.Reflection != nil:
			note := application.Reflection{OperationID: in.OperationID, Revision: in.Revision, Text: *in.Reflection}
			out, err = reader.Reflect(in.Date, in.Detail, note, save)
		default:
			// 従来どおり日付・予定のエラーを先に返し、保存は行わない。
			if _, err = reader.Review(in.Date, in.Detail); err == nil {
				w.WriteHeader(400)
				return
			}
		}
		if err != nil {
			switch err {
			case consult.ErrStale, consult.ErrConflict:
				w.WriteHeader(409)
			case application.ErrReview, consult.ErrCandidate:
				w.WriteHeader(422)
			default:
				w.WriteHeader(503)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}
