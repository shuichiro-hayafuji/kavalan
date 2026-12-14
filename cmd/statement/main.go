// 取得処理は実行ごとのディレクトリに共通形式を保存し、終了結果を通知する。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

var invalid = errors.New("実行情報またはファイルを確認してください")

var rejected = errors.New("新しいCSVを確認できなかったため、未取得として記録しました。")

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, rejected) {
			fmt.Fprintln(os.Stderr, err)
		} else {
			fmt.Fprintln(os.Stderr, "取得結果を作成できませんでした。引数、保存先、完了済みの実行かどうかを確認してください。")
		}
		os.Exit(1)
	}
}

func run(args []string, w io.Writer) error {
	if len(args) == 6 && args[0] == "begin" {
		var key [16]byte
		rand.Read(key[:])
		r := statement.Run{ID: hex.EncodeToString(key[:]), Service: args[2], Alias: args[3], From: args[4], Through: args[5], Started: time.Now().UTC()}
		if !r.Valid(time.Now()) {
			return invalid
		}
		dir := filepath.Join(args[1], r.ID)
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		if err := save(dir, "run.json", r); err != nil {
			return err
		}
		_, err := fmt.Fprintln(w, dir)
		return err
	}
	if len(args) != 3 || args[0] != "finish" {
		return invalid
	}
	dir := args[1]
	data, _, err := read(dir, "run.json", 2048)
	var r statement.Run
	if err != nil || json.Unmarshal(data, &r) != nil || !r.Valid(time.Now()) || filepath.Base(dir) != r.ID {
		return invalid
	}
	reason := rejected
	t := statement.Transfer{Report: statement.Report{Run: r, Outcome: args[2]}}
	if args[2] == "saved" || args[2] == "smbc_csv" || args[2] == "amex_csv" || args[2] == "myjcb_csv" {
		name, maxSize := "statement.csv", int64(256*1024)
		if args[2] != "saved" {
			if args[2] != r.Service+"_csv" {
				return invalid
			}
			name, maxSize = r.Service+".csv", 1024*1024
		}
		data, mtime, err := read(dir, name, maxSize)
		t.Report.Outcome = "saved"
		if err == nil {
			switch args[2] {
			case "smbc_csv":
				t.CSV, err = r.SMBC(data)
			case "amex_csv", "myjcb_csv":
				screen, stamp, e := read(dir, "bill.json", 256*1024)
				if r.Service == "myjcb" && errors.Is(e, os.ErrNotExist) {
					t.CSV, err = r.MyJCB(data, nil)
				} else if e != nil || stamp.Before(r.Started) || stamp.After(time.Now()) {
					err = invalid
				} else if r.Service == "myjcb" {
					t.CSV, err = r.MyJCB(data, screen)
				} else {
					t.CSV, err = r.Amex(data, screen)
				}
			default:
				t.CSV = string(data)
			}
			if err != nil {
				reason = fmt.Errorf("%w %v", rejected, err)
			}
		}
		t.Report.Finished = time.Now().UTC()
		t.Report.Saved = &mtime
		t.Report.Digest = statement.Digest(t.CSV)
		if err != nil || !t.Valid(time.Now()) {
			t = statement.Transfer{Report: statement.Report{Run: r, Outcome: "invalid_file"}}
		}
	} else if args[2] == "invalid_file" {
		return invalid
	}
	t.Report.Finished = time.Now().UTC()
	if !t.Valid(time.Now()) {
		return invalid
	}
	if err := save(dir, "result.statement", t); err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, t.Report.Outcome)
	if t.Report.Outcome == "invalid_file" {
		return reason
	}
	return err
}

// 取得側が保存を完了してから呼ぶ。シンボリックリンク、保存途中の変更、サイズ超過を拒否する。
func read(dir, name string, max int64) ([]byte, time.Time, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > max {
		return nil, time.Time{}, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, time.Time{}, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(info, after) || int64(len(data)) != info.Size() || after.Size() != info.Size() || !info.ModTime().Equal(after.ModTime()) {
		return nil, time.Time{}, invalid
	}
	return data, after.ModTime().UTC(), nil
}

func save(dir, name string, v any) error {
	f, err := os.CreateTemp(dir, ".staging-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), filepath.Join(dir, name))
}
