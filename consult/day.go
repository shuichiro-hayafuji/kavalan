package consult

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// 日別の変更は家計と同じ連番で保存する。写真の本体は登録した版だけに含める。
type DayChange struct {
	Reflection                      *string `json:",omitempty"`
	OperationID, Date, OriginalDate string
	Revision                        int
	Grams                           int
	Photo                           []byte
	Goal                            *HealthGoal `json:",omitempty"`
}
type PhotoRef struct{ ID, Type string }
type DayView struct {
	Version         string
	Date            string
	Revision, Grams int
	Photos          []PhotoRef
}
type dayLog struct {
	reflections map[string]string
	goals       map[string]HealthGoal
	revision    int
	weights     map[string]int
	photos      map[string][]PhotoRef
	originals   map[string][]byte
	operations  map[string]dayReceipt
}
type dayReceipt struct {
	digest   string
	revision int
}

func validDay(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && day >= "0001-01-01"
}
func (b *Book) Day(date string) (DayView, error) {
	if !validDay(date) {
		return DayView{}, ErrCandidate
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return DayView{b.state.Version, date, b.daily.revision, b.daily.weights[date], append([]PhotoRef{}, b.daily.photos[date]...)}, nil
}
func (b *Book) SaveDay(d DayChange) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.saveDay(d, false)
}
func (b *Book) saveDay(d DayChange, replay bool) (int, error) {
	if !validDay(d.Date) || strings.TrimSpace(d.OperationID) == "" || len(d.OperationID) > 128 || len(d.Photo) > 6<<20 {
		return 0, ErrCandidate
	}
	log := &b.daily
	raw, _ := json.Marshal(d)
	digest := sum(raw)
	if prior, ok := log.operations[d.OperationID]; ok {
		if replay || prior.digest != digest {
			return 0, ErrConflict
		}
		return prior.revision, nil
	}
	if d.Revision != log.revision {
		return 0, ErrStale
	}
	var photo PhotoRef
	if d.Reflection != nil {
		date, _ := time.Parse(time.DateOnly, d.Date)
		if date.Weekday() != time.Monday || d.Photo != nil || d.Goal != nil || d.Grams != 0 || d.OriginalDate != "" || utf8.RuneCountInString(*d.Reflection) > 1000 || strings.ContainsRune(*d.Reflection, 0) {
			return 0, ErrCandidate
		}
	} else if d.Goal != nil {
		if d.Photo != nil || d.Grams != 0 || d.OriginalDate != "" || !d.Goal.valid() {
			return 0, ErrCandidate
		}
	} else if d.Photo != nil {
		if d.Grams != 0 || d.OriginalDate != "" {
			return 0, ErrCandidate
		}
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(d.Photo))
		if err != nil || kind != "png" && kind != "jpeg" || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 20000000/cfg.Height {
			return 0, ErrCandidate
		}
		if _, _, err = image.Decode(bytes.NewReader(d.Photo)); err != nil {
			return 0, ErrCandidate
		}
		photo = PhotoRef{sum(d.Photo), "image/" + kind}
		if log.originals[photo.ID] != nil {
			return 0, ErrConflict
		}
	} else {
		if d.Grams < 1 || d.Grams > 999999 {
			return 0, ErrCandidate
		}
		if d.OriginalDate != "" && (!validDay(d.OriginalDate) || log.weights[d.OriginalDate] == 0) {
			return 0, ErrCandidate
		}
		if d.Date != d.OriginalDate && log.weights[d.Date] != 0 {
			return 0, ErrConflict
		}
	}
	if !replay {
		if err := b.journal.save(entry{Day: &d}); err != nil {
			return 0, err
		}
	}
	if log.operations == nil {
		log.operations = map[string]dayReceipt{}
		log.weights = map[string]int{}
		log.photos = map[string][]PhotoRef{}
		log.originals = map[string][]byte{}
	}
	if d.Reflection != nil {
		if log.reflections == nil {
			log.reflections = map[string]string{}
		}
		log.reflections[d.Date] = strings.TrimSpace(*d.Reflection)
	} else if d.Goal != nil {
		if log.goals == nil {
			log.goals = map[string]HealthGoal{}
		}
		log.goals[d.Date] = *d.Goal
	} else if d.Photo != nil {
		log.photos[d.Date] = append(log.photos[d.Date], photo)
		log.originals[photo.ID] = bytes.Clone(d.Photo)
	} else {
		delete(log.weights, d.OriginalDate)
		log.weights[d.Date] = d.Grams
	}
	log.revision++
	log.operations[d.OperationID] = dayReceipt{digest, log.revision}
	return log.revision, nil
}

func (b *Book) dayHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case "GET":
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(q) != 1 || len(q["date"])+len(q["photo"]) != 1 {
			w.WriteHeader(400)
			return
		}
		if id := q.Get("photo"); id != "" {
			b.mu.Lock()
			data := b.daily.originals[id]
			b.mu.Unlock()
			if data == nil {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("Content-Type", http.DetectContentType(data))
			_, _ = w.Write(data)
			return
		}
		day, e := b.Day(q.Get("date"))
		if e != nil {
			w.WriteHeader(422)
			return
		}
		_ = json.NewEncoder(w).Encode(day)
	case "POST":
		if r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 9<<20))
		dec.DisallowUnknownFields()
		var d DayChange
		if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		v, e := b.SaveDay(d)
		switch {
		case errors.Is(e, ErrConflict), errors.Is(e, ErrStale):
			w.WriteHeader(409)
		case errors.Is(e, ErrCandidate):
			w.WriteHeader(422)
		case e != nil:
			w.WriteHeader(503)
		default:
			_ = json.NewEncoder(w).Encode(map[string]int{"Revision": v})
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		w.WriteHeader(405)
	}
}
