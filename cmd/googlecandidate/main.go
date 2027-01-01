// 本人の初回設定だけに使う。本人用サーバーと台帳には接続しない。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

const host = "localhost:19445"
const origin = "http://" + host
const html = `<!doctype html><html lang="ja"><meta charset="utf-8"><title>KAVALAN 本人確認の準備</title>
<main data-deadline="%d"><h1>Googleの本人識別子を確認</h1>
<p>本人として使うアカウントの識別子だけを、このMacに候補として保存します。サーバーには登録しません。</p>
<button>Googleアカウントを選ぶ</button><section></section></main><script src="/candidate.js"></script></html>`

func save(dir, sub string) error {
	return savePrivate(dir, "google-subject.candidate", sub)
}

func savePrivate(dir, filename, value string) error {
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return identity.ErrDenied
	}
	name := filepath.Join(dir, filename)
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, value+"\n")
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(name)
	}
	return err
}

func handler(js []byte, client, nonce string, deadline time.Time, verify func(context.Context, string) (string, error), persist func(string) error) http.Handler {
	var started, finished atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self' https://accounts.google.com/gsi/client; style-src 'self' https://accounts.google.com/gsi/style; frame-src https://accounts.google.com/gsi/; connect-src 'self' https://accounts.google.com/gsi/; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != host || r.URL.RawQuery != "" || r.URL.RawPath != "" {
			w.WriteHeader(403)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /":
			h.Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, html, deadline.UnixMilli())
			return
		case "GET /candidate.js":
			h.Set("Content-Type", "text/javascript")
			w.Write(js)
			return
		}
		if r.Method != "POST" || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != origin || r.Header.Get("X-Kavalan-Client") != "web" {
			w.WriteHeader(403)
			return
		}
		// 古いタブからの送信で、新たな受付の一度限りの処理を消費しない。
		if values := r.Header.Values("X-Kavalan-Candidate"); len(values) != 1 || values[0] != strconv.FormatInt(deadline.UnixMilli(), 10) || !time.Now().Before(deadline) {
			w.WriteHeader(http.StatusGone)
			return
		}
		switch r.URL.Path {
		case "/v1/login/start":
			if !started.CompareAndSwap(false, true) {
				w.WriteHeader(403)
				return
			}
			h.Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(struct{ Nonce, WebClient string }{nonce, client})
		case "/v1/login/finish":
			if !started.Load() || !finished.CompareAndSwap(false, true) {
				w.WriteHeader(403)
				return
			}
			var raw string
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16386))
			if err != nil || r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(data, &raw) != nil || raw == "" {
				w.WriteHeader(400)
				return
			}
			sub, err := verify(r.Context(), raw)
			if err != nil || sub == "" || r.Context().Err() != nil || !time.Now().Before(deadline) {
				w.WriteHeader(401)
				return
			}
			if persist(sub) != nil {
				w.WriteHeader(409)
				return
			}
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	})
}

func run() error {
	client := os.Getenv("KAVALAN_WEB_CLIENT")
	deadline := time.Now().Add(5 * time.Minute)
	nonce, verify, err := identity.BeginGoogleCandidate(client)
	if err != nil {
		return err
	}
	js, err := os.ReadFile("web/dist/google-candidate.js")
	if err != nil || len(js) == 0 {
		return identity.ErrDenied
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(base, "Kavalan")
	if _, err = os.Lstat(filepath.Join(dir, "google-subject.candidate")); !os.IsNotExist(err) {
		return identity.ErrDenied
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:19445")
	if err != nil {
		return err
	}
	defer ln.Close()
	done := make(chan struct{})
	h := handler(js, client, nonce, deadline, verify, func(sub string) error {
		if err := save(dir, sub); err != nil {
			return err
		}
		close(done)
		return nil
	})
	srv := http.Server{Handler: h, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(ln) }()
	fmt.Println("5分以内にこのMacで開いてください。", origin)
	select {
	case <-done:
	case <-time.After(time.Until(deadline)):
		srv.Close()
		return identity.ErrDenied
	case err := <-stopped:
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}
func main() {
	if len(os.Args) > 1 {
		base, err := os.UserConfigDir()
		if err != nil || len(os.Args) != 2 || os.Args[1] != "draft" || draft(filepath.Join(base, "Kavalan"), os.Stdin) != nil {
			fmt.Fprintln(os.Stderr, "本人設定の下書きを作成できません。候補、公開設定、既存の下書きを確認してください。")
			os.Exit(1)
		}
		fmt.Println("このMacに下書きを保存しました。本人登録は行っていません。")
		return
	}
	if run() != nil {
		fmt.Fprintln(os.Stderr, "候補の保存を確認できません。設定と既存の候補を確認してください。")
		os.Exit(1)
	}
	fmt.Println("本人識別子の候補を保存しました。本人登録は行っていません。")
}
