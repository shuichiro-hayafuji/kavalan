// Package weekly は両端末からの週次集計と振り返りの記録を受け付ける。
package weekly

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

type View struct {
	consult.WeekReview
	dayplan.WeekSummary
}

type ReadPlans func() ([]dayplan.RecordedDay, error)

func Handler(b *consult.Book, read ReadPlans) http.HandlerFunc {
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
		week, err := b.Week(in.Date, in.Detail)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		days, err := read()
		if err != nil {
			w.WriteHeader(503)
			return
		}
		summary, err := dayplan.SummarizeWeek(days, week.Start, week.End, in.Detail == "plans")
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if in.Reflection != nil {
			if r.URL.Path != "/v1/week/reflection" {
				w.WriteHeader(400)
				return
			}
			_, err = b.SaveDay(consult.DayChange{OperationID: in.OperationID, Revision: in.Revision, Date: week.Start, Reflection: in.Reflection})
			if err != nil {
				switch err {
				case consult.ErrStale, consult.ErrConflict:
					w.WriteHeader(409)
				case consult.ErrCandidate:
					w.WriteHeader(422)
				default:
					w.WriteHeader(503)
				}
				return
			}
			week, err = b.Week(in.Date, in.Detail)
			if err != nil {
				w.WriteHeader(503)
				return
			}
		} else if r.URL.Path != "/v1/week/review" {
			w.WriteHeader(400)
			return
		}
		out := View{WeekReview: week, WeekSummary: summary}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}
