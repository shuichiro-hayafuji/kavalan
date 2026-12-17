package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

func TestAlerts(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	defer log.SetOutput(old)
	log.SetOutput(&buf)
	report(recovery.BackupStatus{}, nil)
	if buf.Len() != 0 {
		t.Fatal("normal")
	}
	report(recovery.BackupStatus{Expired: true}, nil)
	report(recovery.BackupStatus{Gap: true}, nil)
	report(recovery.BackupStatus{Warning: true}, errors.New("sensitive"))
	if strings.Count(buf.String(), "バックアップ要確認") != 3 || strings.Contains(buf.String(), "sensitive") {
		t.Fatal("alerts")
	}
}

func TestRestoreIncident(t *testing.T) {
	p := fixturePoint(1)
	p.Dump = sha256.Sum256([]byte("sample"))
	now := p.Captured.Add(48 * time.Hour)
	key := strings.Repeat("a", 64)
	check := func(at time.Time, want error) {
		t.Helper()
		got, err := restoreTime("restore-at", []string{key, at.Format(time.RFC3339Nano)}, now)
		if err != nil || !got.Equal(at) || p.CheckArchive(got, strings.NewReader("sample")) != want {
			t.Fatal("unexpected incident decision", at, err)
		}
	}
	check(p.Completed.Add(-time.Nanosecond), recovery.ErrIncomplete)
	check(p.Completed, nil)
	check(p.Captured.Add(24*time.Hour), nil)
	check(p.Captured.Add(24*time.Hour+time.Nanosecond), recovery.ErrExpired)
	for _, args := range [][]string{nil, {key}} {
		got, err := restoreTime("restore", args, now)
		if err != nil || got != now || p.CheckArchive(got, strings.NewReader("sample")) != recovery.ErrExpired {
			t.Fatal("current-time drill changed")
		}
	}
	valid := p.Completed.Format(time.RFC3339Nano)
	for _, args := range [][]string{nil, {key}, {"", valid}, {"latest", valid}, {key, valid, key},
		{key, "2032-12-31T00:01:01"}, {key, "2032-12-31T09:01:01+09:00"},
		{key, now.Add(time.Nanosecond).Format(time.RFC3339Nano)}, {key, valid + " "}} {
		if _, err := restoreTime("restore-at", args, now); err == nil {
			t.Fatal("invalid incident")
		}
	}
}
