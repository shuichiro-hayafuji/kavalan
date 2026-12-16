// Package unixhttp は専用ソケットでHTTPサーバーを起動する。
package unixhttp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// 配信側だけが書き込める専用ディレクトリで起動から停止まで排他する。
func lockSocketDir(path string) (*os.File, error) {
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || !owned(info) {
		return nil, os.ErrPermission
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if current, e := f.Stat(); e != nil || !os.SameFile(current, info) {
		f.Close()
		return nil, os.ErrPermission
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func owned(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

// 旧版のプロセスが動作中の可能性もある。接続拒否を確認した同じソケットだけを片付ける。
func clearStoppedSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 || !owned(info) {
		return os.ErrPermission
	}
	c, err := net.DialTimeout("unix", path, time.Second)
	if err == nil {
		c.Close()
		return syscall.EADDRINUSE
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, current) {
		return os.ErrPermission
	}
	return os.Remove(path)
}

func Serve(ctx context.Context, path string, h http.Handler) error {
	dir, err := lockSocketDir(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err = clearStoppedSocket(path); err != nil {
		return err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(path, 0660); err != nil {
		return err
	}
	srv := http.Server{Handler: h, ReadTimeout: 15 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 55*time.Second)
		defer cancel()
		if err := srv.Shutdown(drain); err != nil {
			return err
		}
		if err := <-done; err != http.ErrServerClosed {
			return err
		}
		return nil
	}
}
