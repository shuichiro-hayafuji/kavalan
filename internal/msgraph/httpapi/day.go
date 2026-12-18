package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

type TaskInput struct {
	Title, Due  string
	ReceiptOnly bool
}
type DayInput struct {
	DeleteIDs       []string
	Task            *TaskInput
	Links           map[string]string
	Day             dayplan.Day
	Key, Digest, ID string
	Missed          bool
	Edits           *[]dayplan.Placement
	Keep            map[string]bool
	Costs           []dayplan.Cost
	Details         bool
	Preferences     *dayplan.Preferences
}

func Handler(balances func(string) map[string]int64, q *msgraph.Queue, c *msgraph.Client, targets msgraph.Check, allowTasks bool) http.Handler {
	var mu sync.Mutex
	drafts := map[string]msgraph.DayDraft{}
	var keys []string
	preferences := Preferences(q)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/day/preferences" || r.URL.Path == "/v1/day/save-preferences" {
			preferences.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/v1/day/pending" {
			var args map[string]json.RawMessage
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
				w.WriteHeader(403)
				return
			}
			if r.URL.RawQuery != "" || d.Decode(&args) != nil || args == nil || len(args) != 0 || d.Decode(new(any)) != io.EOF {
				w.WriteHeader(400)
				return
			}
			var list msgraph.Destination
			if c != nil && allowTasks {
				list = targets.ToDo
			}
			counts, err := q.PendingSummary(list)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(counts)
			return
		}
		var in DayInput
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		var input any = &in
		var retry msgraph.TaskReceipt
		if r.URL.Path == "/v1/day/task-retry" {
			input = &retry
		}
		var history struct{ Key string }
		if r.URL.Path == "/v1/day/task-history" {
			input = &history
		}
		var resume struct{ Key, Digest string }
		checking := r.URL.Path == "/v1/day/check"
		if checking || r.URL.Path == "/v1/day/resume" {
			input = &resume
		}
		if dec.Decode(input) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		if checking || r.URL.Path == "/v1/day/resume" {
			in.Key, in.Digest = resume.Key, resume.Digest
		}
		mu.Lock()
		defer mu.Unlock()
		if !allowTasks && (in.Task != nil || len(in.Links) != 0 || strings.HasPrefix(r.URL.Path, "/v1/day/task")) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		current := func(d msgraph.DayDraft) bool {
			prefs, err := q.Preferences()
			if err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return false
			}
			if d.Preferences.Revision != prefs.Revision {
				w.WriteHeader(http.StatusConflict)
				return false
			}
			return true
		}
		optionsForList := func() ([]dayplan.TaskOption, bool) {
			options, state := c.TaskOptions(r.Context(), targets.ToDo)
			if state == msgraph.Ready {
				return options, true
			}
			if state == msgraph.Denied {
				w.WriteHeader(http.StatusForbidden)
			} else {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
			return nil, false
		}
		var response any
		switch strings.TrimPrefix(r.URL.Path, "/v1/day/") {
		case "task-retry":
			if err := q.RetryTask(r.Context(), c, targets.ToDo, retry); err == msgraph.ErrConflict {
				w.WriteHeader(409)
				return
			} else if err != nil {
				w.WriteHeader(503)
				return
			}
			fallthrough
		case "task-history":
			if history.Key != "" {
				if err := q.CheckTask(r.Context(), c, targets.ToDo, history.Key); err == msgraph.ErrConflict {
					w.WriteHeader(409)
					return
				} else if err != nil {
					w.WriteHeader(503)
					return
				}
			}
			receipts, err := q.TaskHistory(targets.ToDo)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			response = receipts
		case "calendar-access":
			response = targets.Calendar.ID != ""
		case "task-access":
			// ローカルの接続設定のみ。実際の登録先は送信のたびに検証する。
			response = true
		case "task":
			if in.Task == nil || strings.TrimSpace(in.Task.Title) == "" {
				w.WriteHeader(422)
				return
			}
			if !c.CurrentList(r.Context(), targets.ToDo) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			entry := msgraph.Entry{OperationID: in.Key, Title: strings.TrimSpace(in.Task.Title), Due: in.Task.Due}
			batch := msgraph.Batch{Key: in.Key, Kind: msgraph.Task, TargetID: targets.ToDo.ID, Entries: []msgraph.Entry{entry}}
			if err := q.Confirm(batch); err != nil {
				w.WriteHeader(409)
				return
			}
			report, err := q.Resume(r.Context(), c, in.Key)
			if err != nil || len(report.Writes) != 1 {
				w.WriteHeader(503)
				return
			}
			if in.Task.ReceiptOnly {
				response = report.Writes[0]
				break
			}
			if report.Writes[0].Outcome != msgraph.Confirmed {
				w.WriteHeader(503)
				return
			}
			fallthrough
		case "task-options":
			options, ok := optionsForList()
			if !ok {
				return
			}
			response = options
		case "preview":
			prefs, err := q.Preferences()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			var d msgraph.DayDraft
			if in.Key == "" {
				if in.Edits != nil || in.Keep != nil {
					w.WriteHeader(422)
					return
				}
				h, err := q.History()
				if err != nil {
					w.WriteHeader(500)
					return
				}
				if identify(&in.Day) != nil {
					w.WriteHeader(422)
					return
				}
				var options []dayplan.TaskOption
				if len(in.Links) > 0 {
					var ok bool
					options, ok = optionsForList()
					if !ok {
						return
					}
				}
				sources, err := in.Day.LinkSources(targets.ToDo.ID, in.Links, options)
				if err == dayplan.ErrSelection {
					w.WriteHeader(409)
					return
				}
				if err != nil {
					w.WriteHeader(422)
					return
				}
				var b [16]byte
				if _, err := rand.Read(b[:]); err != nil {
					w.WriteHeader(500)
					return
				}
				d = msgraph.DayDraft{Day: in.Day, Sources: sources, History: h, Preferences: prefs, Calendar: targets.Calendar, List: targets.ToDo, Key: hex.EncodeToString(b[:])}
			} else {
				var ok bool
				d, ok = drafts[in.Key]
				if !ok || d.Preferences.Revision != prefs.Revision {
					w.WriteHeader(409)
					return
				}
				d.Edits = in.Edits
				d.Keep = in.Keep
			}
			p, err := d.Preview()
			if err == dayplan.ErrPaused {
				w.WriteHeader(412)
				return
			}
			if err != nil {
				w.WriteHeader(422)
				return
			}
			if !current(d) {
				return
			}
			if in.Key == "" {
				if len(keys) >= 64 {
					delete(drafts, keys[0])
					keys = keys[1:]
				}
				keys = append(keys, d.Key)
			}
			drafts[d.Key] = d
			response = struct {
				Key     string
				Preview msgraph.Preview
			}{d.Key, p}
		case "categories", "compare":
			d, ok := drafts[in.Key]
			if !ok {
				w.WriteHeader(409)
				return
			}
			if !current(d) {
				return
			}
			p, err := d.Preview()
			if err != nil || p.Digest != in.Digest {
				w.WriteHeader(409)
				return
			}
			remaining := balances(p.Date)
			// 別端末で方針を更新した場合、古い案と最新の予算を組み合わせない。
			if !current(d) {
				return
			}
			if r.URL.Path == "/v1/day/categories" {
				names := []string{}
				for cat := range remaining {
					names = append(names, cat)
				}
				sort.Strings(names)
				response = names
			} else {
				a, err := dayplan.Assess(p.Review.Events, in.Costs, remaining, in.Details)
				if err != nil {
					w.WriteHeader(422)
					return
				}
				response = a
			}
		case "confirm":
			d, ok := drafts[in.Key]
			if !ok {
				w.WriteHeader(409)
				return
			}
			p, err := d.Preview()
			if err != nil || !application.ConfirmSelection(p.Review, in.Digest, p.Digest, in.DeleteIDs) {
				w.WriteHeader(409)
				return
			}
			if err := q.ConfirmDay(r.Context(), c, d, in.Digest); err == msgraph.ErrSourceRead {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			} else if err != nil {
				w.WriteHeader(409)
				return
			}
			fallthrough
		case "resume", "check":
			// 再起動後も、本人が確認した内容と同じ登録先だけを再開する。
			recoverDay := q.ResumeDay
			if checking {
				recoverDay = q.CheckDay
			}
			if err := recoverDay(r.Context(), c, targets, in.Key, in.Digest); err == msgraph.ErrConflict {
				w.WriteHeader(409)
				return
			} else if err != nil {
				w.WriteHeader(503)
				return
			}
		case "missed":
			if q.SetMissed(in.Key, in.ID, in.Missed) != nil {
				w.WriteHeader(422)
				return
			}
		case "history":
		default:
			w.WriteHeader(404)
			return
		}
		if response == nil {
			days, err := q.Days()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			response = days
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	})
}
