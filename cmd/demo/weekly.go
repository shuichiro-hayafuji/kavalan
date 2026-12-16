package main

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sort"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

type planLine struct {
	Date, Title string
	Start, End  int
	Missed      bool
}
type weeklyView struct {
	consult.WeekReview
	Planned, Missed int
	Plans           []planLine `json:",omitempty"`
}

func weeklyHandler(b *consult.Book, q *msgraph.Queue) http.HandlerFunc {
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
		days, err := q.Days()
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
		out := weeklyView{WeekReview: week}
		for _, s := range days {
			date := s.Preview.Date
			if date < week.Start || date > week.End {
				continue
			}
			for _, v := range s.Preview.Review.Events {
				missed := slices.Contains(s.Missed, v.ID)
				out.Planned++
				if missed {
					out.Missed++
				}
				if in.Detail == "plans" {
					out.Plans = append(out.Plans, planLine{date, v.Title, v.When.Start, v.When.End, missed})
				}
			}
		}
		sort.Slice(out.Plans, func(i, j int) bool {
			a, b := out.Plans[i], out.Plans[j]
			if a.Date != b.Date {
				return a.Date < b.Date
			}
			if a.Start != b.Start {
				return a.Start < b.Start
			}
			return a.Title < b.Title
		})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}
