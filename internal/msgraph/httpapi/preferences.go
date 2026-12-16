package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

// 方針の読み書きには外部の予定・タスクを登録する権限を渡さない。
type PreferenceStore interface {
	Preferences() (dayplan.Preferences, error)
	SavePreferences(dayplan.Preferences) (dayplan.Preferences, error)
}

func Preferences(store PreferenceStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var in struct{ Preferences *dayplan.Preferences }
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		var out dayplan.Preferences
		var err error
		switch r.URL.Path {
		case "/v1/day/preferences":
			if in.Preferences != nil {
				w.WriteHeader(400)
				return
			}
			out, err = store.Preferences()
		case "/v1/day/save-preferences":
			if in.Preferences == nil {
				w.WriteHeader(400)
				return
			}
			out, err = store.SavePreferences(*in.Preferences)
		default:
			w.WriteHeader(404)
			return
		}
		switch err {
		case nil:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(out)
		case msgraph.ErrConflict:
			w.WriteHeader(409)
		case dayplan.ErrPlan:
			w.WriteHeader(422)
		default:
			w.WriteHeader(503)
		}
	})
}
