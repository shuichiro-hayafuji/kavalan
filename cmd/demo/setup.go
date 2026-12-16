package main

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
)

type demoStorage struct{ primary, backup, witness string }

func (d demoStorage) open(initial *consult.Snapshot) (*consult.Book, error) {
	if d == (demoStorage{}) {
		if initial == nil {
			return nil, nil
		}
		return consult.NewBook(*initial)
	}
	if d.primary == "" || d.backup == "" {
		return nil, consult.ErrRecovery
	}
	if initial == nil {
		return consult.ResumeLocalBook(d.primary, d.backup, d.witness)
	}
	if d.witness != "" {
		return consult.OpenWitnessedBook(d.primary, d.backup, d.witness, *initial)
	}
	return consult.OpenLocalBook(d.primary, d.backup, *initial)
}

type setupStatus struct {
	Ready                bool
	Persistent           bool
	Start, End, ReviewID string
	Balance              *consult.Balance `json:",omitempty"`
}
type openingRequest struct {
	Balance  *consult.Balance
	ReviewID string
}

func setupReply(w http.ResponseWriter, status setupStatus) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(status)
}

// 月の途中からでも当期の利用実績を登録できるように、集計開始日と残高の基準日を分ける。
func openingSnapshot(b consult.Balance) (consult.Snapshot, error) {
	const layout = "2006-01-02T15:04:05Z07:00"
	at, e := time.Parse(layout, b.AsOf)
	at = at.In(time.FixedZone("JST", 9*60*60))
	source := strings.TrimSpace(b.Source)
	if e != nil || at.Year() < 1901 || at.Year() > 9998 || at.Format(layout) != b.AsOf ||
		b.Yen == nil || *b.Yen < -999999999999 || *b.Yen > 999999999999 ||
		source == "" || utf8.RuneCountInString(source) > 60 || strings.ContainsAny(source, "\r\n\x00") {
		return consult.Snapshot{}, consult.ErrCandidate
	}
	first := time.Date(at.Year(), at.Month(), 15, 0, 0, 0, 0, at.Location())
	if at.Before(first) {
		first = first.AddDate(0, -1, 0)
	}
	s := consult.Snapshot{
		Version: rand.Text(), Start: first.Format(time.DateOnly), ForecastStart: at.Format(time.DateOnly),
		End: first.AddDate(0, 6, -1).Format(time.DateOnly), Anchor: 15,
		Opening: *b.Yen, AsOf: b.AsOf, BalanceSource: source,
	}
	_, e = s.Compare(nil)
	return s, e
}

func startHandler(book *consult.Book, storage demoStorage, c *plan.Connection, addr string) http.Handler {
	if book != nil {
		return activeHandler(book, c, addr, storage.primary != "")
	}
	var mu sync.Mutex
	var ready http.Handler
	var pending consult.Snapshot
	mux := http.NewServeMux()
	staticFiles(mux)
	mux.HandleFunc("GET /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		setupReply(w, setupStatus{Persistent: storage.primary != ""})
	})
	mux.HandleFunc("POST /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		var in openingRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if r.Header.Get("Content-Type") != "application/json" || dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if ready != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if in.ReviewID != "" {
			if in.Balance != nil || in.ReviewID != pending.Version {
				w.WriteHeader(409)
				return
			}
			b, e := storage.open(&pending)
			if e != nil {
				w.WriteHeader(503)
				return
			}
			ready = activeHandler(b, c, addr, storage.primary != "")
			created := b.Snapshot().Version == pending.Version
			pending = consult.Snapshot{}
			if !created {
				w.WriteHeader(409)
				return
			}
			setupReply(w, setupStatus{Ready: true, Persistent: storage.primary != ""})
			return
		}
		if in.Balance == nil {
			w.WriteHeader(422)
			return
		}
		s, e := openingSnapshot(*in.Balance)
		if e != nil {
			w.WriteHeader(422)
			return
		}
		in.Balance.Source = s.BalanceSource
		pending = s
		status := setupStatus{Persistent: storage.primary != "", Start: s.ForecastStart, End: s.End, Balance: in.Balance, ReviewID: s.Version}
		setupReply(w, status)
	})
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(409) })
	gate := localOnly(mux, addr)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		h := ready
		mu.Unlock()
		if h == nil {
			h = gate
		}
		h.ServeHTTP(w, r)
	})
}
