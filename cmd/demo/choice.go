package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

type choiceInput struct {
	Input                  dayplan.WeekInput
	Revision, Count        int
	Action, Reason, Digest string
	Rule                   *dayplan.WeekRule
}
type choiceView struct {
	Revision   int
	Past       []dayplan.WeekChoice
	Rule       *dayplan.WeekRule
	Categories []string
	Advice     *dayplan.WeekAdvice
	Digest     string
}

func choiceHandler(b *consult.Book, q *msgraph.Queue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in choiceInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		v := in.Input
		start, e := time.Parse(time.DateOnly, v.Start)
		if e != nil || start.Weekday() != time.Monday || v.Start < "0002-01-01" || v.Start >= "9999-01-01" {
			w.WriteHeader(422)
			return
		}
		c, e := q.Choices()
		if e != nil {
			w.WriteHeader(503)
			return
		}
		out := choiceView{Revision: c.Revision}
		switch r.URL.Path {
		case "/v1/week/rule":
			e = q.UpdateWeekRule(in.Revision, v.Title, in.Rule)
		case "/v1/week/choices":
			if rule, ok := c.Rules[v.Title]; ok {
				out.Rule = &rule
			}
			for _, record := range c.Records {
				if record.Advice.Input.Start == v.Start {
					out.Past = append(out.Past, record)
				}
			}
		case "/v1/week/categories":
			seen := map[string]bool{}
			for i := 0; i < 7; i++ {
				for cat := range b.ActivityBudgets(start.AddDate(0, 0, i).Format(time.DateOnly)) {
					seen[cat] = true
				}
			}
			for cat := range seen {
				out.Categories = append(out.Categories, cat)
			}
			sort.Strings(out.Categories)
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
			a, err := v.Recommend(prefs, c, booked, b.ActivityBudgets)
			if err != nil {
				w.WriteHeader(422)
				return
			}
			out.Advice = &a
			data, _ := json.Marshal(out)
			hash := sha256.Sum256(data)
			out.Digest = hex.EncodeToString(hash[:])
			if r.URL.Path == "/v1/week/choose" {
				if out.Digest != in.Digest || in.Revision != c.Revision {
					w.WriteHeader(409)
					return
				}
				e = q.SaveChoice(in.Revision, dayplan.WeekChoice{Advice: a, Action: in.Action, Reason: in.Reason, Count: in.Count, Shared: in.Rule})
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
