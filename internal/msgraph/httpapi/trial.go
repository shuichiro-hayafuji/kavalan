package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/application"
)

type TrialReader interface {
	Choices() (dayplan.Choices, error)
	Preferences() (dayplan.Preferences, error)
	History() (dayplan.History, error)
}

func identify(day *dayplan.Day) error {
	for i := range day.Activities {
		a := &day.Activities[i]
		if a.Optional {
			return dayplan.ErrPlan
		}
		a.Title = strings.TrimSpace(a.Title)
		id := sha256.Sum256([]byte(a.Title))
		a.ID = hex.EncodeToString(id[:])
	}
	return nil
}

type TrialResult struct {
	Date                 string
	ExternalCalendarRead bool
	application.Candidate
	Categories []string
	Budget     []dayplan.Assessment
}

// Trial は試算に必要な読み取り権限だけを受け取る。外部登録用のキーは発行しない。
func Trial(reader TrialReader, balances func(string) map[string]int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
			w.WriteHeader(403)
			return
		}
		var in struct {
			Day       dayplan.Day
			Selection *dayplan.WeekSelection
			Costs     []dayplan.Cost
			Details   bool
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		if identify(&in.Day) != nil {
			w.WriteHeader(422)
			return
		}
		if in.Selection != nil {
			choices, e := reader.Choices()
			if e != nil {
				w.WriteHeader(503)
				return
			}
			if in.Selection.Check(choices, in.Day, in.Costs) != nil {
				w.WriteHeader(409)
				return
			}
		}
		prefs, err := reader.Preferences()
		if err != nil {
			w.WriteHeader(503)
			return
		}
		history, err := reader.History()
		if err != nil {
			w.WriteHeader(503)
			return
		}
		candidate, err := (application.Draft{Day: in.Day, Preferences: prefs, History: history}).Preview()
		if err == dayplan.ErrPaused {
			w.WriteHeader(412)
			return
		}
		if err != nil {
			w.WriteHeader(422)
			return
		}
		out := TrialResult{Date: in.Day.Date, Candidate: candidate}
		remaining := balances(in.Day.Date)
		for name := range remaining {
			out.Categories = append(out.Categories, name)
		}
		slices.Sort(out.Categories)
		if in.Costs != nil {
			out.Budget, err = dayplan.Assess(candidate.Review.Events, in.Costs, remaining, in.Details)
			if err != nil {
				w.WriteHeader(422)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
}
