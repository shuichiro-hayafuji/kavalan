package recovery

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWatchSchedule(t *testing.T) {
	start := time.Date(2032, 12, 31, 1, 59, 0, 0, japan).UTC()
	var w Watch
	now := start
	clock := func() time.Time { return now }
	if s := w.Status(now); !s.Missing || !s.Warning {
		t.Fatal(s)
	}
	var captures []time.Time
	save := func(ctx context.Context) (Point, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("missing timeout")
		}
		p := sample()
		p.Captured = now
		p.Completed = now
		captures = append(captures, now)
		return p, nil
	}
	for i := 0; i < 72*60; i++ {
		if _, err := w.Tick(t.Context(), clock, save); err != nil {
			t.Fatal(err)
		}
		if s := w.Status(now); s.Warning != !now.Add(45*time.Minute).Before(s.Deadline) || s.Gap || s.Expired || s.Missing {
			t.Fatal(s)
		}
		now = now.Add(time.Minute)
	}
	if len(captures) != 4 {
		t.Fatal(captures)
	}
	for i, at := range captures[1:] {
		if !at.Equal(start.Add(time.Minute + time.Duration(i)*24*time.Hour)) {
			t.Fatal(at)
		}
	}
}

func TestWatchRetry(t *testing.T) {
	p := sample()
	// 午後の初回退避から翌朝の定時実行に進める。
	p.Captured = p.Captured.Add(12 * time.Hour)
	p.Completed = p.Completed.Add(12 * time.Hour)
	now := p.Captured.Add(12 * time.Hour)
	clock := func() time.Time { return now }
	w, err := ResumeWatch(now, p)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("storage")
	fail := func(context.Context) (Point, error) { now = now.Add(time.Minute); return sample(), failure }
	if ran, err := w.Tick(t.Context(), clock, fail); !ran || err != failure {
		t.Fatal(ran, err)
	}
	s := w.Status(now)
	if !s.Warning || !s.Next.Equal(now.Add(15*time.Minute)) || !s.Captured.Equal(p.Captured) {
		t.Fatal(s)
	}
	now = s.Next.Add(-time.Nanosecond)
	if ran, err := w.Tick(t.Context(), clock, fail); ran || err != nil {
		t.Fatal(ran, err)
	}
	now = s.Next
	if ran, err := w.Tick(t.Context(), clock, func(context.Context) (Point, error) { return p, nil }); !ran || err != ErrIncomplete {
		t.Fatal("stale success", ran, err)
	}
	now = p.Captured.Add(24 * time.Hour)
	if s = w.Status(now); s.Expired || !s.Warning {
		t.Fatal(s)
	}
	save := func(context.Context) (Point, error) {
		if s := w.Status(now); !s.Running || !s.Captured.Equal(p.Captured) {
			t.Fatal(s)
		}
		if ran, err := w.Tick(t.Context(), clock, fail); ran || err != nil {
			t.Fatal("overlap")
		}
		next := sample()
		next.Captured = now
		now = now.Add(time.Second)
		if !w.Status(now).Expired {
			t.Fatal("late")
		}
		next.Completed = now
		return next, nil
	}
	if ran, err := w.Tick(t.Context(), clock, save); !ran || err != nil {
		t.Fatal(ran, err)
	}
	if s = w.Status(now); !s.Gap || s.Expired || s.Warning || s.Running {
		t.Fatal(s)
	}
}

func TestWatchRestart(t *testing.T) {
	dir := privateStore(t)
	p := sample()
	id, err := p.SaveManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadManifest(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ResumeWatch(p.Captured, got); err != ErrIncomplete {
		t.Fatal("future completion")
	}
	now := p.Captured.Add(25 * time.Hour)
	w, err := ResumeWatch(now, got)
	if err != nil || !w.Status(now).Expired {
		t.Fatal("expired", err)
	}
	clock := func() time.Time { return now }
	slow := func(context.Context) (Point, error) {
		p.Captured = now
		now = now.Add(31 * time.Minute)
		p.Completed = now
		return p, nil
	}
	if ran, err := w.Tick(t.Context(), clock, slow); !ran || err != ErrIncomplete || !w.Status(now).Expired {
		t.Fatal("timeout")
	}
}

func TestWatchOutage(t *testing.T) {
	p := sample()
	// 午後の初回退避から翌朝の定時実行に進める。
	p.Captured = p.Captured.Add(12 * time.Hour)
	p.Completed = p.Completed.Add(12 * time.Hour)
	now := p.Captured.Add(13 * time.Hour)
	w, err := ResumeWatch(now, p)
	if err != nil || !w.Status(now).Warning {
		t.Fatal("missed slot", err)
	}
	clock := func() time.Time { return now }
	attempts := 0
	save := func(ctx context.Context) (Point, error) {
		attempts++
		if attempts <= 40 {
			return Point{}, ErrDump
		}
		next := sample()
		next.Captured = now
		next.Completed = now
		return next, nil
	}
	for minute := 0; minute <= 600; minute++ {
		ran, err := w.Tick(t.Context(), clock, save)
		if ran != (minute%15 == 0) || (ran && minute < 600 && err != ErrDump) {
			t.Fatal(minute, ran, err)
		}
		s := w.Status(now)
		if s.Expired || s.Gap || s.Warning != (minute < 600) {
			t.Fatal(minute, s)
		}
		now = now.Add(time.Minute)
	}
	if attempts != 41 || !w.Status(now).Captured.Equal(p.Captured.Add(23*time.Hour)) {
		t.Fatal(attempts)
	}
}

func TestNightlySafetySlot(t *testing.T) {
	start := time.Date(2032, 12, 31, 2, 0, 0, 0, japan).UTC()
	now := start
	clock := func() time.Time { return now }
	var w Watch
	w.EnableSafetySlot()
	var p Point
	save := func(context.Context) (Point, error) {
		p = sample()
		p.Captured = now
		now = now.Add(30 * time.Minute)
		p.Completed = now
		return p, nil
	}
	tick := func(w *Watch, fn Capture) {
		t.Helper()
		if ran, err := w.Tick(t.Context(), clock, fn); !ran || err != nil {
			t.Fatal(ran, err)
		}
		if s := w.Status(now); s.Gap || s.Expired || s.Missing || s.Running {
			t.Fatal(s)
		}
	}
	tick(&w, save)
	early := time.Date(2033, 1, 1, 0, 30, 0, 0, japan)
	if s := w.Status(now); !s.Next.Equal(early) {
		t.Fatal(s)
	}
	now = early.Add(-time.Second)
	if ran, err := w.Tick(t.Context(), clock, save); ran || err != nil {
		t.Fatal("early", err)
	}
	now = early.UTC()
	fail := func(context.Context) (Point, error) {
		if ran, err := w.Tick(t.Context(), clock, save); ran || err != nil {
			t.Fatal("overlap", err)
		}
		now = now.Add(30 * time.Minute)
		return Point{}, ErrDump
	}
	if ran, err := w.Tick(t.Context(), clock, fail); !ran || err != ErrDump {
		t.Fatal(ran, err)
	}
	s := w.Status(now)
	if !s.Captured.Equal(start) || !s.Warning || s.Expired || !s.Next.Equal(early.Add(45*time.Minute)) {
		t.Fatal(s)
	}
	now = s.Next
	tick(&w, save)
	if !start.Add(24 * time.Hour).Equal(now.Add(15 * time.Minute)) {
		t.Fatal(now)
	}
	restarted, err := ResumeWatch(now, p)
	if err != nil {
		t.Fatal(err)
	}
	restarted.EnableSafetySlot()
	for i := range 6 {
		expected := start.AddDate(0, 0, i/2+1)
		if i%2 != 0 {
			expected = expected.Add(22*time.Hour + 30*time.Minute)
		}
		if s := restarted.Status(now); !s.Next.Equal(expected) {
			t.Fatal(i, s)
		}
		now = expected
		tick(restarted, save)
	}
	now = p.Captured.Add(25 * time.Hour)
	late, err := ResumeWatch(now, p)
	if err != nil {
		t.Fatal(err)
	}
	late.EnableSafetySlot()
	if s := late.Status(now); !s.Expired || !s.Warning || s.Next.After(now) {
		t.Fatal(s)
	}
	if ran, err := late.Tick(t.Context(), clock, save); !ran || err != nil || !late.Status(now).Gap {
		t.Fatal("outage", err)
	}
}

func TestDailyCompletionDelay(t *testing.T) {
	p := sample()
	p.Captured = time.Date(2032, 12, 31, 2, 0, 0, 0, japan)
	p.Completed = p.Captured.Add(time.Minute)
	now := p.Captured.Add(22*time.Hour + 30*time.Minute)
	w, err := ResumeWatch(now, p)
	if err != nil {
		t.Fatal(err)
	}
	due := p.Captured.Add(24 * time.Hour)
	if s := w.Status(now); !s.Next.Equal(due) || s.Warning {
		t.Fatal(s)
	}
	now = due.Add(time.Second)
	if s := w.Status(now); !s.Expired || !s.Warning {
		t.Fatal(s)
	}
	ran, err := w.Tick(t.Context(), func() time.Time { return now }, func(context.Context) (Point, error) {
		p.Captured = now
		now = now.Add(time.Minute)
		p.Completed = now
		return p, nil
	})
	if s := w.Status(now); err != nil || !ran || !s.Gap || s.Expired || !s.Next.Equal(due.Add(24*time.Hour)) {
		t.Fatal(s, err)
	}
}
