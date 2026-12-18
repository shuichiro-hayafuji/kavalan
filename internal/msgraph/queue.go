//go:build darwin || linux

package msgraph

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/application"
)

const Failed = dayplan.Failed

type Removal struct{ ListID, TaskID, Title, Revision string }
type Batch struct {
	Key      string
	Kind     Kind
	TargetID string
	Entries  []Entry
	Remove   []Removal
}

type Status struct{ Outcome, Detail State }
type Report struct {
	Writes     []Status
	Deletes    []State
	NeedsLogin bool
}

func (b Batch) valid() bool {
	if !operation.MatchString(b.Key) || !validID(b.TargetID) || len(b.Entries) == 0 || len(b.Entries) > 100 || len(b.Remove) > 100 || b.Kind != Event && len(b.Remove) > 0 {
		return false
	}
	seen := map[string]bool{}
	for _, e := range b.Entries {
		if _, ok := e.payload(b.Kind); !ok || seen[e.OperationID] {
			return false
		}
		seen[e.OperationID] = true
	}
	tasks := map[string]bool{}
	for _, r := range b.Remove {
		if !validID(r.ListID) || !validID(r.TaskID) || r.ListID != b.Remove[0].ListID || tasks[r.TaskID] || strings.TrimSpace(r.Title) == "" || !validRevision(r.Revision) || !utf8.ValidString(r.Title) || !utf8.ValidString(r.Revision) {
			return false
		}
		tasks[r.TaskID] = true
	}
	return true
}

// Confirm は本人が確定した内容だけを保存する。通信は行わない。
func (q *Queue) Confirm(b Batch) error {
	if !b.valid() {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		if err := j.add(b); err != nil {
			return err
		}
		return save()
	})
}

func (j *journal) add(b Batch) error {
	if old, ok := j.Batches[b.Key]; ok {
		a, _ := json.Marshal(old.Plan)
		v, err := json.Marshal(b)
		if err != nil || string(a) != string(v) {
			return ErrConflict
		}
		return nil
	}
	used := map[string]bool{}
	for _, r := range j.Batches {
		for _, e := range r.Plan.Entries {
			used[e.OperationID] = true
		}
	}
	r := &record{Plan: b}
	for _, e := range b.Entries {
		if used[e.OperationID] {
			return ErrConflict
		}
		r.Writes = append(r.Writes, progress{Outcome: Unchecked, Detail: Unchecked})
	}
	for range b.Remove {
		r.Deletes = append(r.Deletes, Unchecked)
	}
	j.Batches[b.Key] = r
	return nil
}

func (r *record) report() Report {
	out := Report{Deletes: r.Deletes, NeedsLogin: r.TargetLogin}
	for _, p := range r.Writes {
		out.Writes = append(out.Writes, Status{p.Outcome, p.Detail})
		out.NeedsLogin = out.NeedsLogin || p.Detail == SignIn
	}
	for _, s := range r.Deletes {
		out.NeedsLogin = out.NeedsLogin || s == SignIn
	}
	return out
}

func (q *Queue) Reports() (map[string]Report, error) {
	out := map[string]Report{}
	err := q.locked(false, func(j *journal, _ func() error) error {
		for key, r := range j.Batches {
			out[key] = r.report()
		}
		return nil
	})
	return out, err
}

// Resume は1回分の復旧処理。送信前に結果不明を永続化して、強制終了後の再送を防ぐ。
func (q *Queue) Resume(ctx context.Context, c *Client, key string) (Report, error) {
	var out Report
	if c == nil {
		return out, ErrConflict
	}
	err := q.locked(false, func(j *journal, save func() error) error {
		// 日別計画の一部だけを単独操作として再開しない。
		for _, d := range j.Days {
			if slices.Contains(d.Keys, key) {
				return ErrConflict
			}
		}
		r := j.Batches[key]
		if r == nil {
			return ErrConflict
		}
		if err := q.resumeRecord(ctx, c, r, save); err != nil {
			return err
		}
		out = r.report()
		return nil
	})
	return out, err
}

func (q *Queue) resumeRecord(ctx context.Context, c *Client, r *record, save func() error) error {
	b := r.Plan
	d := Destination{b.Kind, b.TargetID, Ready, Ready}
	return application.Resume(ctx, r.Writes, r.Deletes, delivery{c, d, b, q.now}, save)
}

type delivery struct {
	client      *Client
	destination Destination
	batch       Batch
	now         func() time.Time
}

func (o delivery) Expired(i int) bool {
	return application.Expired(o.batch.Kind, o.batch.Entries[i].Start, o.now())
}
func (o delivery) Create(ctx context.Context, i int) Result {
	return o.client.create(ctx, o.destination, o.batch.Entries[i], o.now)
}
func (o delivery) Reconcile(ctx context.Context, i int, id string) (string, State) {
	e := o.batch.Entries[i]
	if id == "" {
		return o.client.Find(ctx, o.destination, e)
	}
	return id, o.client.Verify(ctx, o.destination, e, id)
}
func (o delivery) Remove(ctx context.Context, i int) State {
	return o.client.remove(ctx, o.batch.Remove[i])
}

func (c *Client) remove(ctx context.Context, r Removal) State {
	d := c.resolve(ctx, Task)
	if d.Read != Ready {
		return d.Read
	}
	if d.Eligibility != Ready {
		return d.Eligibility
	}
	if d.ID != r.ListID {
		return Mismatch
	}
	path := d.path() + "/" + url.PathEscape(r.TaskID)
	var got struct {
		ID, Title string
		Revision  string `json:"@odata.etag"`
	}
	state := c.call(ctx, http.MethodGet, path, nil, &got)
	current := dayplan.Source{ListID: d.ID, TaskID: got.ID, Title: got.Title, Revision: got.Revision}
	if decision := application.RemovalState(dayplan.Source(r), current, state); decision != Ready {
		return decision
	}
	if s := c.callWithRevision(ctx, http.MethodDelete, path, nil, nil, r.Revision); s != Ready {
		return s
	}
	return Confirmed
}
