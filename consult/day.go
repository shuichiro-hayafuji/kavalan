package consult

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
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
	reflections  map[string]string
	goals        map[string]HealthGoal
	revision     int
	weights      map[string]int
	photos       map[string][]PhotoRef
	originals    map[string][]byte
	photoRecords map[string]int
	operations   map[string]dayReceipt
}
type dayReceipt struct {
	digest   string
	revision int
}

func validDay(day string) bool { return domain.ValidDay(day) }
func (b *Book) Day(date string) (DayView, error) {
	if !validDay(date) {
		return DayView{}, ErrCandidate
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return DayView{b.state.Version, date, b.daily.revision, b.daily.weights[date], append([]PhotoRef{}, b.daily.photos[date]...)}, nil
}
func (b *Book) SaveDay(d DayChange) (int, error) {
	if d.Photo != nil {
		return b.savePhoto(d, decodePhoto)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.saveDay(d, false)
}

// replayDigest はメモリ内の再送判定専用。保存済みの形式は変えない。
// 原本をBase64に変換せず、写真なしと空の写真も区別する。
func (d DayChange) replayDigest() (string, string) {
	var photoID string
	if d.Photo != nil {
		photoID = sum(d.Photo)
		d.Photo = nil
	}
	raw, _ := json.Marshal(d)
	return sum(raw) + photoID, photoID
}
func (b *Book) saveDay(d DayChange, replay bool) (int, error) {
	if !d.validRequest() {
		return 0, ErrCandidate
	}
	digest, photoID := d.replayDigest()
	var photo PhotoRef
	if photoID != "" {
		if !replay {
			return 0, ErrCandidate
		}
		photo = PhotoRef{photoID, decodePhoto(d.Photo)}
	}
	return b.commitDay(d, replay, digest, photo)
}

func (d DayChange) edit() application.DayEdit {
	return application.DayEdit{Measurement: domain.Measurement{Date: d.Date, OriginalDate: d.OriginalDate, Grams: d.Grams}, Reflection: d.Reflection, Goal: d.Goal, Photo: d.Photo != nil}
}
func (d DayChange) validRequest() bool { return d.edit().ValidRequest(d.OperationID, len(d.Photo)) }
func dayError(e error) error {
	if e == domain.ErrOccupied {
		return ErrConflict
	}
	return ErrCandidate
}
func (log *dayLog) check(d DayChange, replay bool, digest string) (int, error) {
	prior, ok := log.operations[d.OperationID]
	switch application.CheckRevision(log.revision, d.Revision, ok, replay, prior.digest == digest) {
	case application.Repeated:
		return prior.revision, nil
	case application.Conflict:
		return 0, ErrConflict
	case application.Stale:
		return 0, ErrStale
	default:
		return 0, nil
	}
}
func (b *Book) commitDay(d DayChange, replay bool, digest string, photo PhotoRef) (int, error) {
	log := &b.daily
	if rev, err := log.check(d, replay, digest); err != nil || rev != 0 {
		return rev, err
	}
	edit := d.edit()
	if e := edit.Check(log.weights, photo.ID != "" && photo.Type != "", log.hasPhoto(photo.ID)); e != nil {
		return 0, dayError(e)
	}
	if !replay {
		if err := b.saveRecord(entry{Day: &d}); err != nil {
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
		if b.records != nil && b.records.reader != nil {
			if log.photoRecords == nil {
				log.photoRecords = make(map[string]int)
			}
			log.photoRecords[photo.ID] = b.records.revision
		} else {
			log.originals[photo.ID] = bytes.Clone(d.Photo)
		}
	} else {
		edit.Measurement.Apply(log.weights)
	}
	log.revision++
	log.operations[d.OperationID] = dayReceipt{digest, log.revision}
	return log.revision, nil
}

func (d *dayLog) hasPhoto(id string) bool {
	return d.originals[id] != nil || d.photoRecords[id] > 0
}

// 原本は追記専用。DBの応答を待つ間は他の記録を止めない。
func (b *Book) readPhoto(ctx context.Context, id string) ([]byte, error) {
	b.mu.Lock()
	data, rev := b.daily.originals[id], b.daily.photoRecords[id]
	b.mu.Unlock()
	if rev != 0 {
		var err error
		data, err = b.records.reader.ReadPhoto(ctx, rev)
		if err != nil || len(data) == 0 {
			return nil, ErrRecovery
		}
	}
	if data != nil && sum(data) != id {
		return nil, ErrRecovery
	}
	return data, nil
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
			data, err := b.readPhoto(r.Context(), id)
			if err != nil {
				w.WriteHeader(503)
				return
			}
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
