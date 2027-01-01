package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

func TestRetentionAudit(t *testing.T) {
	archive, dir := testPrivate(t), testPrivate(t)
	now := fixturePoint(1).Completed
	const day = 24 * time.Hour
	var oldest string
	for i, age := range []time.Duration{31 * day, 7*day + time.Nanosecond, 7 * day, 2 * day, day} {
		p := fixturePoint(i + 1)
		p.Captured = now.Add(-age)
		p.Completed = p.Captured.Add(time.Second)
		data := []byte{byte(i + 1)}
		// 直近2世代は同じダンプを参照する。
		if age <= 2*day {
			data = []byte{4, 5, 6}
		}
		p.Dump = sha256.Sum256(data)
		p.Inventory.Photos["photo"] = p.Dump
		path := filepath.Join(archive, fmt.Sprintf("%x.dump", p.Dump))
		if i == 0 {
			oldest = path
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := savePoint(archive, dir, p); err != nil {
			t.Fatal(err)
		}
	}
	current := map[string]recovery.Digest{"new": {9}, "duplicate": sha256.Sum256([]byte{4, 5, 6})}
	free := func(string) (uint64, error) { return reserveBytes, nil }
	result, err := auditRetention(archive, dir, now, current, free)
	if recovery.OwnerRetentionDays != 7 {
		t.Fatal("owner retention must be seven days")
	}
	// 7日境界の2世代はほぼ重なる。直近2世代は退避中の各1秒を除く。
	covered := 3*day - 3*time.Second + time.Nanosecond
	week := coverage{Points: 3, Photos: 3, DumpBytes: 4, Unverified: 7*day - covered}
	month := coverage{Points: 4, Photos: 4, DumpBytes: 5, Unverified: 30*day - covered}
	if err != nil || result[recovery.OwnerRetentionDays] != week || result[30] != month {
		t.Fatal(result, err)
	}
	if _, err := os.Stat(oldest); err != nil {
		t.Fatal("expired dump removed")
	}
	reject := func(at time.Time, space func(string) (uint64, error), want error) {
		t.Helper()
		got, err := auditRetention(archive, dir, at, current, space)
		if got != nil || !errors.Is(err, want) {
			t.Fatal(got, err)
		}
	}
	reject(now.Add(time.Second), free, recovery.ErrExpired)
	reject(now, func(string) (uint64, error) { return reserveBytes - 1, nil }, recovery.ErrIncomplete)
	reject(now, func(string) (uint64, error) { return 0, os.ErrPermission }, recovery.ErrIncomplete)
	orphan := filepath.Join(archive, "unverified.dump")
	if err := os.WriteFile(orphan, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(now, free, recovery.ErrManifest)
	if err := os.Remove(orphan); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldest, []byte{9}, 0600); err != nil {
		t.Fatal(err)
	}
	reject(now, free, recovery.ErrDump)
}

func TestRetentionAfterCaptureConflict(t *testing.T) {
	archive, dir := testPrivate(t), testPrivate(t)
	p := fixturePoint(1)
	data := []byte("sample")
	p.Dump = sha256.Sum256(data)
	if err := os.WriteFile(filepath.Join(archive, fmt.Sprintf("%x.dump", p.Dump)), data, 0600); err != nil {
		t.Fatal(err)
	}
	id, err := savePoint(archive, dir, p)
	if err != nil {
		t.Fatal(err)
	}
	conflict := p
	for _, delta := range []time.Duration{-1, 0, 1} {
		_, err := priorGeneration(archive, dir, p.Captured.Add(delta), nil)
		if delta > 0 && err != nil || delta <= 0 && !errors.Is(err, recovery.ErrManifest) {
			t.Fatal("new capture", delta, err)
		}
	}
	conflict.Completed = p.Completed.Add(time.Second)
	if _, err := savePoint(archive, dir, conflict); !errors.Is(err, recovery.ErrManifest) {
		t.Fatal("conflicting completion", err)
	}
	if got, err := savePoint(archive, dir, p); err != nil || got != id {
		t.Fatal("original retry", err)
	}
	free := func(string) (uint64, error) { return reserveBytes, nil }
	result, err := auditRetention(archive, dir, conflict.Completed, p.Inventory.Photos, free)
	if err != nil || result[recovery.OwnerRetentionDays].Points != 1 {
		t.Fatal("original generation should remain auditable", result, err)
	}
}

func TestWeeklyCoverage(t *testing.T) {
	if (coverage{}).continuous() {
		t.Fatal("missing report")
	}
	now := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	free := func(string) (uint64, error) { return reserveBytes, nil }
	for _, skip := range []bool{false, true} {
		archive, dir := testPrivate(t), testPrivate(t)
		var older string
		for hours := 180; hours > 0; hours -= 12 {
			if skip && hours == 120 {
				continue
			}
			p := fixturePoint(hours)
			p.Captured = now.Add(-time.Duration(hours) * time.Hour)
			p.Completed = p.Captured.Add(time.Nanosecond)
			data := []byte{byte(hours)}
			p.Dump = sha256.Sum256(data)
			p.Inventory.Photos["photo"] = p.Dump
			path := filepath.Join(archive, fmt.Sprintf("%x.dump", p.Dump))
			if hours == 96 {
				older = path
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := savePoint(archive, dir, p); err != nil {
				t.Fatal(err)
			}
		}
		current := map[string]recovery.Digest{}
		result, err := auditRetention(archive, dir, now, current, free)
		want := time.Duration(0)
		if skip {
			want = time.Nanosecond
		}
		c := result[recovery.OwnerRetentionDays]
		if err != nil || c.BeforeFirst != 0 || c.Unverified != want || c.continuous() == skip || result[30].continuous() {
			t.Fatal(skip, result, err)
		}
		if err := os.WriteFile(older, []byte("broken"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := auditRetention(archive, dir, now, current, free); !errors.Is(err, recovery.ErrDump) {
			t.Fatal(err)
		}
	}
}
