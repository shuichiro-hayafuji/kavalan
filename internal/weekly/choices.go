package weekly

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
		c, e := q.Choices()
		if e != nil {
			w.WriteHeader(503)
			return
		}
		out := application.ChoiceView{Revision: c.Revision}
		switch r.URL.Path {
		case "/v1/week/rule":
			e = q.UpdateWeekRule(in.Revision, v.Title, in.Rule)
		case "/v1/week/choices":
			out = in.History(c)
		case "/v1/week/categories":
			out.Categories = application.Categories(start, b.ActivityBudgets)
		case "/v1/week/propose", "/v1/week/choose":
			days, err := q.Days()
			if err != nil {
				w.WriteHeader(503)
				return
			}
			prefs, err := q.Preferences()
			if err != nil {
				w.WriteHeader(503)
				return
			}
			booked := map[string][]string{}
			for _, s := range days {
				date := s.Preview.Date
				for _, v := range s.Preview.Review.Events {
					booked[date] = append(booked[date], v.Title)
				}
			}
			out, err = (application.ChoiceBasis{Choices: c, Preferences: prefs, Booked: booked}).Propose(v, b.ActivityBudgets)
			if err != nil {
				w.WriteHeader(422)
				return
			}

			data, err := json.Marshal(out)
			if err != nil {
				w.WriteHeader(500)
				return
			}
			hash := sha256.Sum256(data)
			out.Digest = hex.EncodeToString(hash[:])
			if r.URL.Path == "/v1/week/choose" {
				choice, err := in.Decide(out)
				if err == application.ErrChoiceChanged {
					w.WriteHeader(409)
					return
				}
				if err != nil {
					w.WriteHeader(422)
					return
				}
				e = q.SaveChoice(in.Revision, choice)
			}
		default:
			w.WriteHeader(404)
			return
		}
		if e != nil {
			if e == msgraph.ErrConflict {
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
