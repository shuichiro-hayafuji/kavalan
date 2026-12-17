package consult

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

type HealthGoal = domain.HealthGoal
type Pace = domain.Pace

type Energy = domain.Energy
type EnergySummary = domain.EnergySummary
type Health = domain.Health
type Finding = domain.Finding

func (b *Book) Health(date string) (Health, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var h Health
	at, err := application.HealthDate(date)
	if err != nil {
		return h, ErrCandidate
	}
	week, items, _, err := b.state.weekInputs(at)
	if err != nil {
		return h, err
	}
	h = week.Health(at, b.daily.weights, b.daily.goals, items)
	h.Revision = b.daily.revision
	return h, nil
}

func (b *Book) healthHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(405)
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 1 || len(q["date"]) != 1 {
		w.WriteHeader(400)
		return
	}
	h, e := b.Health(q.Get("date"))
	if e != nil {
		w.WriteHeader(422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h)
}

type estimateInput struct {
	Date, Mode         string
	HeightMM, Revision int
}
type suggestion = domain.Suggestion

func (b *Book) estimate(q estimateInput) (suggestion, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.daily.revision != q.Revision {
		return suggestion{}, ErrStale
	}
	s, err := domain.Estimate(b.daily.weights, q.Date, q.Mode, q.HeightMM)
	if err != nil {
		return suggestion{}, ErrCandidate
	}
	return s, nil
}

func (b *Book) estimateHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		w.WriteHeader(415)
		return
	}
	var input estimateInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	dec.DisallowUnknownFields()
	if r.URL.RawQuery != "" || dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	result, e := b.estimate(input)
	if e == ErrStale {
		w.WriteHeader(409)
		return
	}
	if e != nil {
		w.WriteHeader(422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
