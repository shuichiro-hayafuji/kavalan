package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"golang.org/x/oauth2"
)

// 10A・12Bの設計試験専用。実際の認可、鍵、保存先には接続しない。
type renewalTrial struct {
	renewing     sync.Mutex
	deleteFailed bool
	remove       func(string) error
	checkpoint   func(string)
	mu           sync.Mutex
	path         string
	key          cipher.AEAD
	binding      []byte
	link         *graphLink
	client       *http.Client
}

func newTrial(t *testing.T, dir string, key []byte, subject string, tr http.RoundTripper) *renewalTrial {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	_, _, targets := msgraph.NewDemo()
	return &renewalTrial{
		checkpoint: func(string) {},
		remove:     os.Remove,
		path:       filepath.Join(dir, "refresh"),
		key:        box,
		binding:    []byte("v1\x00ledger\x00app\x00read\x00" + subject),
		link:       &graphLink{binding: graphBinding{subject: subject, targets: targets, transport: tr}},
		client:     &http.Client{Transport: tr, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (v *renewalTrial) replace(refresh string) error {
	sealed := v.key.Seal(nil, nil, []byte(refresh), v.binding)
	f, err := os.OpenFile(v.path+".pending", os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(sealed)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	v.checkpoint("staged")
	if err := os.Rename(f.Name(), v.path); err != nil {
		return err
	}
	v.checkpoint("renamed")
	return v.syncDir()
}

// 書き込み途中のファイルは認可に使わない。単一プロセスで更新を直列化する。
func (v *renewalTrial) discardPending() error {
	if err := os.Remove(v.path + ".pending"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (v *renewalTrial) syncDir() error {
	dir, err := os.Open(filepath.Dir(v.path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func (v *renewalTrial) disconnect() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.retireLocked()
}

// 解除と失効で同じ手順を使う。削除を再試行する際も旧ファイルを有効に戻さない。
func (v *renewalTrial) retireLocked() error {
	v.link.disconnect()
	v.deleteFailed = true
	retired := v.path + ".retired"
	if err := os.Rename(v.path, retired); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := v.syncDir(); err != nil {
		return err
	}
	if err := v.discardPending(); err != nil {
		return err
	}
	if err := v.remove(retired); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := v.syncDir(); err != nil {
		return err
	}
	v.deleteFailed = false
	return nil
}

func (v *renewalTrial) resume(ctx context.Context) bool {
	if !v.renewing.TryLock() {
		return false
	}
	defer v.renewing.Unlock()
	v.mu.Lock()
	if _, err := os.Lstat(v.path + ".retired"); !errors.Is(err, os.ErrNotExist) || v.deleteFailed {
		v.deleteFailed = true
		v.mu.Unlock()
		return false
	}
	gen := v.link.beginReconnect()
	if v.discardPending() != nil {
		v.mu.Unlock()
		return false
	}
	data, err := os.ReadFile(v.path)
	v.mu.Unlock()
	if err != nil {
		return false
	}
	plain, err := v.key.Open(nil, nil, data, v.binding)
	if err != nil || len(plain) == 0 {
		return false
	}
	// 送り先は固定し、テストのRoundTripperで応答する。更新は毎回読み取り専用。
	config := oauth2.Config{ClientID: "app", ClientSecret: "fixture-secret", Endpoint: oauth2.Endpoint{
		TokenURL: "https://login.microsoftonline.com/consumers/oauth2/v2.0/token", AuthStyle: oauth2.AuthStyleInParams}}
	tok, err := config.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, v.client), &oauth2.Token{RefreshToken: string(plain)}).Token()
	var rejection *oauth2.RetrieveError
	if errors.As(err, &rejection) && rejection.ErrorCode == "invalid_grant" {
		v.mu.Lock()
		defer v.mu.Unlock()
		if v.link.generation == gen {
			_ = v.retireLocked()
		}
		return false
	}
	if err != nil || tok == nil || tok.RefreshToken == "" || ctx.Err() != nil {
		return false
	}
	scope, _ := tok.Extra("scope").(string)
	// 試験対象は予定表の読み取りだけ。過去の書き込み許可を引き継がない。
	if scope != "Calendars.ReadBasic" && scope != "Calendars.ReadWrite" {
		return false
	}
	access := (&oauth2.Token{TokenType: tok.TokenType, AccessToken: tok.AccessToken, Expiry: tok.Expiry}).WithExtra(map[string]any{"scope": "Calendars.ReadBasic"})
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.link.acceptGrant(ctx, gen, v.link.binding.subject, access) {
		return false
	}
	if err := v.replace(tok.RefreshToken); err != nil {
		v.link.disconnect()
		return false
	}
	return true
}

type renewalTransport struct {
	t                           *testing.T
	want                        string
	calls, reads                int
	entered, release            chan struct{}
	reject, outage, omitRefresh bool
}

func (tr *renewalTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response := func(status int, body string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	switch r.URL.String() {
	case "https://login.microsoftonline.com/consumers/oauth2/v2.0/token":
		tr.calls++
		if r.Method != "POST" || r.ParseForm() != nil || r.PostForm.Get("grant_type") != "refresh_token" || r.PostForm.Get("refresh_token") != tr.want || r.PostForm.Get("client_id") != "app" || r.PostForm.Get("client_secret") != "fixture-secret" {
			tr.t.Error("unexpected exchange")
			return nil, io.ErrUnexpectedEOF
		}
		if tr.entered != nil {
			close(tr.entered)
			<-tr.release
		}
		if tr.outage {
			return nil, io.ErrUnexpectedEOF
		}
		if tr.reject {
			return response(400, `{"error":"invalid_grant"}`), nil
		}
		if tr.omitRefresh {
			return response(200, `{"access_token":"session-only","expires_in":3600,"token_type":"Bearer","scope":"Calendars.ReadBasic"}`), nil
		}
		return response(200, `{"access_token":"session-only","refresh_token":"fixture-next","expires_in":3600,"token_type":"Bearer","scope":"Calendars.ReadWrite"}`), nil
	case "https://graph.microsoft.com/v1.0/me/calendar?$select=id,canEdit":
		tr.reads++
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer session-only" {
			tr.t.Error("unexpected graph access")
			return nil, io.ErrUnexpectedEOF
		}
		return response(200, `{"id":"calendar","canEdit":true}`), nil
	default:
		tr.t.Error("unexpected destination")
		return nil, io.ErrUnexpectedEOF
	}
}

func TestMicrosoftRenewalTrial(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	for _, mode := range []string{"rotate", "other-account", "wrong-key", "tampered", "revoked", "offline", "disconnect-in-flight"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			tr := &renewalTransport{t: t, want: "fixture-first"}
			seed := newTrial(t, dir, key, "person", tr)
			if err := seed.replace(tr.want); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(seed.path)
			if err != nil || bytes.Contains(data, []byte(tr.want)) {
				t.Fatal("unprotected")
			}
			v := newTrial(t, dir, key, "person", tr)
			switch mode {
			case "other-account":
				v = newTrial(t, dir, key, "different", tr)
			case "wrong-key":
				v = newTrial(t, dir, make([]byte, 32), "person", tr)
			case "tampered":
				data[len(data)-1] ^= 1
				if err := os.WriteFile(seed.path, data, 0600); err != nil {
					t.Fatal(err)
				}
			case "offline":
				tr.outage = true
			case "revoked":
				tr.reject = true
			case "disconnect-in-flight":
				tr.entered = make(chan struct{})
				tr.release = make(chan struct{})
				done := make(chan bool, 1)
				go func() { done <- v.resume(t.Context()) }()
				select {
				case <-tr.entered:
				case <-time.After(3 * time.Second):
					t.Fatal("no exchange")
				}
				if v.resume(t.Context()) {
					t.Fatal("parallel exchange")
				}
				if err := v.disconnect(); err != nil {
					t.Fatal(err)
				}
				close(tr.release)
				if <-done || tr.reads != 0 || v.link.initial.graph != nil {
					t.Fatal("stale grant")
				}
				if _, err := os.Stat(v.path); !os.IsNotExist(err) {
					t.Fatal("credential restored")
				}
				return
			}
			if mode != "rotate" {
				expected := 0
				if tr.reject || tr.outage {
					expected = 1
				}
				if v.resume(t.Context()) || tr.calls != expected || tr.reads != 0 || v.link.initial.graph != nil {
					t.Fatal("unexpected grant")
				}
				if tr.reject {
					if _, e := os.Stat(v.path); v.deleteFailed || !os.IsNotExist(e) {
						t.Fatal("revoked credential retained")
					}
				}
				if tr.outage {
					tr.outage = false
					if !v.resume(t.Context()) || tr.calls != 2 || tr.reads != 1 {
						t.Fatal("transient failure lost grant")
					}
				}
				return
			}
			if !v.resume(t.Context()) || tr.reads != 1 || v.link.initial.graph == nil || strings.Join(v.link.initial.scopes, " ") != "Calendars.ReadBasic" {
				t.Fatal("resume")
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 {
				t.Fatal("extra files")
			}
			info, err := os.Stat(v.path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal("permissions")
			}
			after, err := os.ReadFile(v.path)
			if err != nil || bytes.Equal(after, data) || bytes.Contains(after, []byte("fixture-next")) || bytes.Contains(after, []byte("session-only")) {
				t.Fatal("rotation")
			}
			tr.want = "fixture-next"
			restarted := newTrial(t, dir, key, "person", tr)
			if !restarted.resume(t.Context()) || tr.calls != 2 || tr.reads != 2 {
				t.Fatal("rotated refresh")
			}
			if restarted.disconnect() != nil || restarted.disconnect() != nil || newTrial(t, dir, key, "person", tr).resume(t.Context()) || tr.calls != 2 {
				t.Fatal("disconnect")
			}
		})
	}
}

func TestMicrosoftRenewalTrialDeletionFailure(t *testing.T) {
	for _, mode := range []string{"disconnect", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			key := make([]byte, 32)
			rand.Read(key)
			dir := t.TempDir()
			tr := &renewalTransport{t: t, want: "fixture-first", omitRefresh: true}
			v := newTrial(t, dir, key, "person", tr)
			if err := v.replace(tr.want); err != nil {
				t.Fatal(err)
			}
			// 更新応答で再発行がなければ、元の更新用トークンで再接続できる。
			if !v.resume(t.Context()) {
				t.Fatal("initial refresh")
			}
			v = newTrial(t, dir, key, "person", tr)
			if !v.resume(t.Context()) || tr.calls != 2 || tr.reads != 2 {
				t.Fatal("missing refresh token after restart")
			}
			v.remove = func(string) error { return os.ErrPermission }
			if mode == "revoked" {
				tr.reject = true
				if v.resume(t.Context()) || tr.calls != 3 {
					t.Fatal("revoked")
				}
				tr.reject = false
			} else if !errors.Is(v.disconnect(), os.ErrPermission) {
				t.Fatal("false success")
			}
			if !v.deleteFailed || v.link.initial.graph != nil {
				t.Fatal("still active")
			}
			if _, err := os.Stat(v.path + ".retired"); err != nil {
				t.Fatal(err)
			}
			calls := tr.calls
			restarted := newTrial(t, dir, key, "person", tr)
			if v.resume(t.Context()) || restarted.resume(t.Context()) || !restarted.deleteFailed || tr.calls != calls || tr.reads != 2 {
				t.Fatal("resumed during deletion")
			}
			if err := restarted.disconnect(); err != nil || restarted.deleteFailed {
				t.Fatal("retry", err)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 0 || newTrial(t, dir, key, "person", tr).resume(t.Context()) || tr.calls != calls {
				t.Fatal("credential retained")
			}
		})
	}
}

// 子プロセスではdeferを実行せず、置換の直前または直後で終了する。
func TestMicrosoftRenewalTrialInterrupted(t *testing.T) {
	const stopped = 73
	if point := os.Getenv("KAVALAN_TEST_RENEWAL_STOP"); point != "" {
		dir, err := os.Getwd()
		if err != nil || !strings.HasPrefix(filepath.Base(dir), "kavalan-renewal-") || (point != "staged" && point != "renamed") {
			t.Fatal("invalid test directory or checkpoint")
		}
		key := make([]byte, 32)
		if _, err := io.ReadFull(os.Stdin, key); err != nil {
			t.Fatal(err)
		}
		tr := &renewalTransport{t: t, want: "fixture-first"}
		v := newTrial(t, ".", key, "person", tr)
		v.checkpoint = func(step string) {
			if point == step {
				os.Exit(stopped)
			}
		}
		v.resume(t.Context())
		t.Fatal("checkpoint missed")
	}
	for _, mode := range []string{"staged", "renamed", "old-revoked", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			dir, err := os.MkdirTemp(t.TempDir(), "kavalan-renewal-")
			if err != nil {
				t.Fatal(err)
			}
			key := make([]byte, 32)
			rand.Read(key)
			tr := &renewalTransport{t: t, want: "fixture-first"}
			seed := newTrial(t, dir, key, "person", tr)
			if err := seed.replace(tr.want); err != nil {
				t.Fatal(err)
			}
			point := "staged"
			if mode == "renamed" {
				point = "renamed"
				tr.want = "fixture-next"
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestMicrosoftRenewalTrialInterrupted$")
			cmd.Dir = dir
			cmd.Env = []string{"KAVALAN_TEST_RENEWAL_STOP=" + point}
			cmd.Stdin = bytes.NewReader(key)
			var exit *exec.ExitError
			if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != stopped {
				t.Fatalf("interruption: %v", err)
			}
			pending := seed.path + ".pending"
			if _, err := os.Stat(pending); (point == "staged" && err != nil) || (point == "renamed" && !os.IsNotExist(err)) {
				t.Fatal("unexpected stage", err)
			}
			restarted := newTrial(t, dir, key, "person", tr)
			switch mode {
			case "disconnect":
				if restarted.disconnect() != nil || tr.calls != 0 {
					t.Fatal("disconnect")
				}
			case "old-revoked":
				tr.reject = true
				if restarted.resume(t.Context()) || tr.calls != 1 || tr.reads != 0 || restarted.link.initial.graph != nil {
					t.Fatal("revoked")
				}
			default:
				if !restarted.resume(t.Context()) || tr.calls != 1 || tr.reads != 1 {
					t.Fatal("restart")
				}
				if err := restarted.disconnect(); err != nil {
					t.Fatal(err)
				}
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatal("credential files retained", err)
			}
		})
	}
}
