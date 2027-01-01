package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOwnerHealth(t *testing.T) {
	a, d := testPrivate(t), testPrivate(t)
	p := fixturePoint(1)
	data := []byte("private-fixture")
	p.Dump = sha256.Sum256(data)
	free := func(path string) (uint64, error) {
		if path == a {
			return reserveBytes + uint64(len(data)), nil
		}
		return reserveBytes, nil
	}
	now := p.Completed
	check := func(expected string) {
		t.Helper()
		h := inspect(a, d, now, free)
		text := h.report()
		if h.state != expected || h.ok() != (expected == "正常") || strings.Contains(text, a) || strings.Contains(text, d) || strings.Contains(text, "private") || strings.Contains(text, fmt.Sprintf("%x", p.Dump)) {
			t.Fatal(text)
		}
	}
	check("未作成")
	id, err := savePoint(a, d, p)
	if err != nil {
		t.Fatal(err)
	}
	check("照合失敗")
	path := filepath.Join(a, fmt.Sprintf("%x.dump", p.Dump))
	write := func(file string, body []byte) {
		t.Helper()
		if err := os.WriteFile(file, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, data)
	check("正常")
	for _, tc := range []struct {
		extra uint64
		want  string
	}{
		{0, "不足"},
		{uint64(len(data) - 1), "不足"},
		{uint64(len(data)), "確保"},
		{^uint64(0) - reserveBytes, "確保"},
	} {
		h := inspect(a, d, now, func(path string) (uint64, error) {
			if path == a {
				return reserveBytes + tc.extra, nil
			}
			return reserveBytes, nil
		})
		if h.low || h.unknown || h.state != "正常" || h.ok() != (tc.want == "確保") || !strings.Contains(h.report(), "同容量の退避後の予備領域="+tc.want) {
			t.Fatalf("extra=%d %s", tc.extra, h.report())
		}
	}
	if h := inspect(a, d, now, free); !h.deadline.Equal(p.Captured.Add(24*time.Hour)) || !strings.Contains(h.report(), "+09:00") {
		t.Fatal(h.report())
	}
	for _, volume := range []string{a, d} {
		h := inspect(a, d, now, func(path string) (uint64, error) {
			if path == volume {
				return reserveBytes - 1, nil
			}
			return reserveBytes, nil
		})
		if !h.low || h.ok() || h.state != "正常" {
			t.Fatal(h.report())
		}
	}
	h := inspect(a, d, now, func(string) (uint64, error) { return 0, os.ErrPermission })
	if !h.unknown || h.ok() || !strings.Contains(h.report(), "同容量の退避後の予備領域=未確認") {
		t.Fatal(h.report())
	}
	now = p.Captured.Add(23*time.Hour + 30*time.Minute)
	check("更新要確認")
	now = p.Captured.Add(24*time.Hour + time.Second)
	check("期限超過")
	write(path, []byte("different"))
	check("照合失敗")
	if h := inspect(a, d, now, free); !strings.Contains(h.report(), "同容量の退避後の予備領域=未確認") {
		t.Fatal(h.report())
	}
	write(path, data)
	write(proofPath(d, id), []byte("bad"))
	check("照合失敗")
	if err = os.Remove(filepath.Join(d, "latest")); err != nil {
		t.Fatal(err)
	}
	check("照合失敗")
	if got, err := os.ReadFile(path); err != nil || string(got) != string(data) {
		t.Fatal("archive changed")
	}
	if _, err := available(a); err != nil {
		t.Fatal(err)
	}
}

func TestLatestRequiresPrivateGeneration(t *testing.T) {
	a, d := testPrivate(t), testPrivate(t)
	p := fixturePoint(1)
	data := []byte("private-fixture")
	p.Dump = sha256.Sum256(data)
	id, err := savePoint(a, d, p)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a, fmt.Sprintf("%x.dump", p.Dump))
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	ctrl := proofPath(d, id)
	if err = os.Remove(ctrl); err != nil {
		t.Fatal(err)
	}
	reject := func() {
		t.Helper()
		if _, e := latest(a, d); e == nil {
			t.Fatal("latest accepted")
		}
		if _, e := priorGeneration(a, d, p.Completed, nil); e == nil {
			t.Fatal("watch accepted")
		}
	}
	reject()
	if err = migrateLatest(a, d, strings.Repeat("a", 64), p.Completed); err == nil {
		t.Fatal("wrong generation")
	}
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if e := migrateLatest(a, d, fmt.Sprintf("%x", id), p.Completed); e == nil {
		t.Fatal("public dump")
	}
	if err = os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if e := migrateLatest(a, d, fmt.Sprintf("%x", id), p.Captured); e == nil {
		t.Fatal("future completion")
	}
	if _, e := os.Lstat(ctrl); !os.IsNotExist(e) {
		t.Fatal("proof recreated")
	}
	if e := migrateLatest(a, d, fmt.Sprintf("%x", id), p.Completed); e != nil {
		t.Fatal(e)
	}
	if _, e := latest(a, d); e != nil {
		t.Fatal(e)
	}
	if err = os.WriteFile(ctrl, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	reject()
	if e := migrateLatest(a, d, fmt.Sprintf("%x", id), p.Completed); e == nil {
		t.Fatal("bad proof replaced")
	}
}
