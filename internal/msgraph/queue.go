//go:build darwin || linux

package msgraph

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

const Failed State = "failed"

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
		r.Writes = append(r.Writes, progress{Unchecked, Unchecked, ""})
	}
	for range b.Remove {
		r.Deletes = append(r.Deletes, Unchecked)
	}
	j.Batches[b.Key] = r
	return nil
}

func (r *record) report() Report {
	out := Report{Deletes: r.Deletes}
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
	err := q.locked(false, func(j *journal, save func() error) error {
		r := j.Batches[key]
		if r == nil {
			return ErrConflict
		}
		b := r.Plan
		d := Destination{b.Kind, b.TargetID, Ready, Ready}
		complete := true
		for i, e := range b.Entries {
			p := &r.Writes[i]
			if p.Outcome == Confirmed || p.Outcome == Skipped {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			switch {
			case p.Outcome == Unknown:
				if p.ID == "" {
					p.ID, p.Detail = c.Find(ctx, d, e)
				} else {
					p.Detail = c.Verify(ctx, d, e, p.ID)
				}
				if p.Detail == Confirmed {
					p.Outcome = Confirmed
				}
			case b.Kind == Event && !q.now().Before(e.Start):
				*p = progress{Skipped, Skipped, ""}
			default:
				*p = progress{Unknown, Unknown, ""}
				if err := save(); err != nil {
					return err
				}
				res := c.create(ctx, d, e, q.now)
				p.ID, p.Detail = res.ExternalID, res.Write
				switch res.Write {
				case Confirmed:
					p.Detail = res.ReadBack
					if p.Detail == Confirmed {
						p.Outcome = Confirmed
					}
				case Unknown, Skipped:
					p.Outcome = res.Write
				default:
					p.Outcome = Failed
				}
			}
			if err := save(); err != nil {
				return err
			}
			complete = complete && (p.Outcome == Confirmed || p.Outcome == Skipped)
		}
		if complete {
			for i, task := range b.Remove {
				if r.Deletes[i] == Confirmed {
					continue
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				r.Deletes[i] = Unknown
				if err := save(); err != nil {
					return err
				}
				r.Deletes[i] = c.remove(ctx, task)
				if err := save(); err != nil {
					return err
				}
			}
		}
		out = r.report()
		return nil
	})
	return out, err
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
	if state == Missing {
		return Confirmed
	}
	if state != Ready {
		return state
	}
	if got.ID != r.TaskID || got.Title != r.Title || got.Revision != r.Revision {
		return Mismatch
	}
	if s := c.callWithRevision(ctx, http.MethodDelete, path, nil, nil, r.Revision); s != Ready {
		return s
	}
	return Confirmed
}
