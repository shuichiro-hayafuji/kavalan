//go:build darwin || linux

package msgraph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/application"
)

// DayDraft はサーバーが保持する本人の入力と、提案時点の履歴を使う。
// 再操作時に新しい履歴で初案を組み直さない。
type DayDraft struct {
	Key            string
	Day            dayplan.Day
	History        dayplan.History
	Preferences    dayplan.Preferences
	Calendar, List Destination
	Selected       []string
	Edits          *[]dayplan.Placement
	Sources        map[string][]dayplan.Source
	Keep           map[string]bool
}

type Preview struct {
	Date    string
	Review  dayplan.Review
	Plan    dayplan.Plan
	Digest  string
	Applied []dayplan.Preference
}
type confirmedDay struct {
	Preview Preview
	Keys    []string
	Missed  []string
}

func digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (d DayDraft) prepare() (Preview, []Batch, error) {
	if !operation.MatchString(d.Key) || !d.Calendar.valid() || d.Calendar.Kind != Event {
		return Preview{}, nil, ErrConflict
	}
	candidate, err := (application.Draft{Day: d.Day, History: d.History, Preferences: d.Preferences, Selected: d.Selected, Edits: d.Edits, Sources: d.Sources, Keep: d.Keep}).Preview()
	if err != nil {
		return Preview{}, nil, err
	}
	review := candidate.Review
	if len(review.Delete)+len(review.Create) > 0 && (!d.List.valid() || d.List.Kind != Task) {
		return Preview{}, nil, ErrConflict
	}
	midnight, err := time.ParseInLocation(time.DateOnly, d.Day.Date, time.FixedZone("JST", 9*3600))
	if err != nil {
		return Preview{}, nil, err
	}
	makeID := func(kind Kind, id string) string { return digest([]string{d.Key, string(kind), id}) }
	events := Batch{Key: makeID(Event, ""), Kind: Event, TargetID: d.Calendar.ID}
	for _, v := range review.Events {
		events.Entries = append(events.Entries, Entry{OperationID: makeID(Event, v.ID), Title: v.Title,
			Start: midnight.Add(time.Duration(v.When.Start) * time.Minute), End: midnight.Add(time.Duration(v.When.End) * time.Minute)})
	}
	for _, s := range review.Delete {
		if s.ListID != d.List.ID {
			return Preview{}, nil, ErrConflict
		}
		events.Remove = append(events.Remove, Removal(s))
	}
	batches := []Batch{events}
	if len(review.Create) > 0 {
		tasks := Batch{Key: makeID(Task, ""), Kind: Task, TargetID: d.List.ID}
		for _, v := range review.Create {
			tasks.Entries = append(tasks.Entries, Entry{OperationID: makeID(Task, v.ID), Title: v.Title, Due: v.Due})
		}
		batches = append(batches, tasks)
	}
	for _, b := range batches {
		if !b.valid() {
			return Preview{}, nil, ErrConflict
		}
	}
	p := Preview{Date: d.Day.Date, Review: review, Plan: candidate.Plan, Applied: candidate.Applied}
	p.Digest = confirmationDigest(p, batches)
	if p.Digest == "" {
		return Preview{}, nil, ErrConflict
	}
	return p, batches, nil
}

func confirmationDigest(p Preview, batches []Batch) string {
	p.Digest = ""
	return digest(struct {
		Preview Preview
		Batches []Batch
	}{p, batches})
}

// CheckDay は保存済みの確定単位を照合し、登録結果だけを更新する。
func (q *Queue) CheckDay(ctx context.Context, c *Client, targets Check, key, expected string) error {
	if c == nil || expected == "" {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		day, ok := j.Days[key]
		if !ok || day.Preview.Digest != expected {
			return ErrConflict
		}
		if err := j.checkDay(day, targets); err != nil {
			return err
		}
		unknown := false
		for _, k := range day.Keys {
			r := j.Batches[k]
			unknown = unknown || slices.ContainsFunc(r.Writes, func(p progress) bool { return p.Outcome == Unknown })
		}
		if !unknown {
			return nil
		}
		if ok, err := j.currentTargets(ctx, c, targets, day.Keys, save); !ok {
			return err
		}
		for _, k := range day.Keys {
			r := j.Batches[k]
			d := targets.Calendar
			if r.Plan.Kind == Task {
				d = targets.ToDo
			}
			if err := application.CheckUnknown(ctx, r.Writes, delivery{c, d, r.Plan, q.now}, save); err != nil {
				return err
			}
		}
		return nil
	})
}

// ResumeDay は本人が選んだ計画だけを再開する。送信先が変わった場合は一件も実行しない。
func (q *Queue) ResumeDay(ctx context.Context, c *Client, targets Check, key, expected string) error {
	if c == nil || expected == "" {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		day, ok := j.Days[key]
		if !ok || day.Preview.Digest != expected {
			return ErrConflict
		}
		if err := j.checkDay(day, targets); err != nil {
			return err
		}
		if !slices.ContainsFunc(day.Keys, func(k string) bool { return j.Batches[k].pending() }) {
			return nil
		}
		if ok, err := j.currentTargets(ctx, c, targets, day.Keys, save); !ok {
			return err
		}
		for _, k := range day.Keys {
			if err := q.resumeRecord(ctx, c, j.Batches[k], save); err != nil {
				return err
			}
		}
		return nil
	})
}

// Preview は本人用の確認内容を返す。元タスクの識別子を含むためログに出さない。
func (d DayDraft) Preview() (Preview, error) {
	p, _, err := d.prepare()
	return p, err
}

var ErrSourceRead = errors.New("元タスクを確認できません")

// ConfirmDay は確認画面の内容、登録対象、履歴を一度のファイル置換で確定する。
func (q *Queue) ConfirmDay(ctx context.Context, c *Client, d DayDraft, expected string) error {
	p, batches, err := d.prepare()
	if err != nil {
		return err
	}
	if expected != p.Digest {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		var previous *string
		if old, ok := j.Days[d.Key]; ok {
			previous = &old.Preview.Digest
		}
		accepted, replay := application.Confirmation(expected, p.Digest, previous, digest(j.Preferences) == digest(d.Preferences))
		if !accepted {
			return ErrConflict
		}
		if replay {
			return nil
		}
		// 確定後は元タスクが削除済みでも同じ操作を再開できる。
		if selected := p.Review.ConfirmationSources(d.Sources); len(selected) > 0 {
			if c == nil {
				return ErrSourceRead
			}
			options, state := c.TaskOptions(ctx, d.List)
			if state != Ready || ctx.Err() != nil {
				return ErrSourceRead
			}
			if !d.Day.SourcesCurrent(d.List.ID, selected, options) {
				return ErrConflict
			}
		}
		r := confirmedDay{Preview: p}
		for _, b := range batches {
			if j.Batches[b.Key] != nil {
				return ErrConflict
			}
			if err := j.add(b); err != nil {
				return err
			}
			r.Keys = append(r.Keys, b.Key)
		}
		if j.Days == nil {
			j.Days = map[string]confirmedDay{}
		}
		j.Days[d.Key] = r
		return save()
	})
}

func (q *Queue) SetMissed(key, id string, missed bool) error {
	return q.locked(false, func(j *journal, save func() error) error {
		r, ok := j.Days[key]
		if !ok {
			return ErrConflict
		}
		next, changed, err := application.MarkMissed(r.Preview.Review.History.Included, r.Missed, id, missed)
		if err != nil {
			return ErrConflict
		}
		if !changed {
			return nil
		}
		r.Missed = next
		j.Days[key] = r
		return save()
	})
}

func (q *Queue) History() (dayplan.History, error) {
	records := map[string]dayplan.Outcome{}
	err := q.locked(false, func(j *journal, _ func() error) error {
		for k, r := range j.Days {
			o := r.Preview.Review.History
			o.Missed = r.Missed
			records[k] = o
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return dayplan.Summarize(records)
}

type DayStatus struct {
	Preview Preview
	Missed  []string
	Events  Report
	Tasks   *Report
}

func (q *Queue) Days() (map[string]DayStatus, error) {
	out := map[string]DayStatus{}
	err := q.locked(false, func(j *journal, _ func() error) error {
		for k, r := range j.Days {
			if len(r.Keys) < 1 || len(r.Keys) > 2 || j.Batches[r.Keys[0]] == nil {
				return ErrJournal
			}
			s := DayStatus{Preview: r.Preview, Missed: r.Missed, Events: j.Batches[r.Keys[0]].report()}
			if len(r.Keys) == 2 {
				t := j.Batches[r.Keys[1]]
				if t == nil {
					return ErrJournal
				}
				report := t.report()
				s.Tasks = &report
			}
			out[k] = s
		}
		return nil
	})
	return out, err
}

func (j *journal) checkDay(day confirmedDay, targets Check) error {
	if day.Preview.Digest == "" {
		return ErrConflict
	}
	var batches []Batch
	for _, k := range day.Keys {
		r := j.Batches[k]
		if r == nil || r.Plan.Key != k {
			return ErrJournal
		}
		batches = append(batches, r.Plan)
	}
	if !targets.matchesDay(batches) || confirmationDigest(day.Preview, batches) != day.Preview.Digest {
		return ErrConflict
	}

	return nil
}

func (r *record) pending() bool {
	return application.Pending(r.Writes, r.Deletes)
}

// Recover は現在の接続先と確定内容を照合してから、未完了の処理を一度ずつ進める。
func (q *Queue) Recover(ctx context.Context, c *Client, targets Check) error {
	if c == nil {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		attached := map[string]bool{}
		var required []string
		for _, day := range j.Days {
			pending := false
			for _, key := range day.Keys {
				r := j.Batches[key]
				if r == nil || attached[key] {
					return ErrJournal
				}
				attached[key] = true
				pending = pending || r.pending()
			}
			if pending {
				if err := j.checkDay(day, targets); err != nil {
					return err
				}
				required = append(required, day.Keys...)
			}
		}
		var keys []string
		for key, r := range j.Batches {
			if !r.pending() {
				continue
			}
			if !attached[key] && !targets.available().Matches(r.Plan.deliveryTarget()) {
				return ErrConflict
			}
			if !attached[key] {
				required = append(required, key)
			}
			keys = append(keys, key)
		}
		if ok, err := j.currentTargets(ctx, c, targets, required, save); !ok {
			return err
		}
		slices.Sort(keys)
		for _, key := range keys {
			if err := q.resumeRecord(ctx, c, j.Batches[key], save); err != nil {
				return err
			}
		}
		return nil
	})
}

// RecordedDays は保存済みの計画だけを返す。外部への再送や取得は行わない。
func (q *Queue) RecordedDays() ([]dayplan.RecordedDay, error) {
	days, err := q.Days()
	if err != nil {
		return nil, err
	}
	out := make([]dayplan.RecordedDay, 0, len(days))
	for _, d := range days {
		out = append(out, dayplan.RecordedDay{Date: d.Preview.Date, Events: d.Preview.Review.Events, Missed: d.Missed})
	}
	return out, nil
}

func (q *Queue) ScheduleSummary(date string) (dayplan.ScheduleSummary, error) {
	days, err := q.Days()
	var result dayplan.ScheduleSummary
	if err != nil {
		return result, err
	}
	for _, d := range days {
		if d.Preview.Date == date {
			result.Count(d.Preview.Plan)
		}
	}
	return result, nil
}

// PendingSummary は予定に付随するタスクと削除を確定単位にまとめる。
// 単独のタスクは現在の専用リストで履歴を確認できるものに限る。
type PendingSummary struct {
	Plans, Tasks int
}

func (q *Queue) PendingSummary(list Destination) (PendingSummary, error) {
	var result PendingSummary
	err := q.locked(false, func(j *journal, _ func() error) error {
		for _, day := range j.Days {
			pending := false
			for _, key := range day.Keys {
				r := j.Batches[key]
				if r == nil {
					return ErrJournal
				}
				pending = pending || r.pending()
			}
			if pending {
				result.Plans++
			}
		}
		if list.Kind == Task && list.valid() {
			for _, r := range j.standaloneTasks(list) {
				if r.pending() {
					result.Tasks++
				}
			}
		}
		return nil
	})
	return result, err
}
