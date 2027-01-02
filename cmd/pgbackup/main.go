package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

const store = "/archive/private"
const proof = "/witness/private"

func dumpPath(d recovery.Digest) string { return fmt.Sprintf("%s/%x.dump", store, d) }

func publish(p recovery.Point) error {
	id, err := savePoint(store, proof, p)
	if err == nil {
		log.Printf("照合済みの復元点 %x", id)
	}
	return err
}

func latest(archive, dir string) (recovery.Point, error) {
	id, err := readProof(dir + "/latest")
	if err != nil {
		return recovery.Point{}, err
	}
	return selectedPoint(archive, dir, fmt.Sprintf("%x", id))
}

func report(s recovery.BackupStatus, err error) {
	if err != nil || s.Warning || s.Gap || s.Expired {
		log.Printf("バックアップ要確認 失敗=%t 未取得=%t 期限超過=%t 前回超過=%t 期限=%s 次回=%s", err != nil, s.Missing, s.Expired, s.Gap, s.Deadline.UTC(), s.Next.UTC())
	}
}

// 障害復旧では記録した発生時刻と世代を明示し、別の世代に切り替えない。
func restoreTime(mode string, args []string, now time.Time) (time.Time, error) {
	if mode == "restore" && len(args) <= 1 {
		return now, nil
	}
	if mode != "restore-at" || len(args) != 2 {
		return time.Time{}, recovery.ErrIncomplete
	}
	at, err := time.Parse(time.RFC3339Nano, args[1])
	if err != nil || at.IsZero() || at.After(now) || at.UTC().Format(time.RFC3339Nano) != args[1] {
		return time.Time{}, recovery.ErrIncomplete
	}
	if _, err := generationID(args[0]); err != nil {
		return time.Time{}, err
	}
	return at, nil
}

func run(mode string, args ...string) error {
	if mode == "copy-receipt" && len(args) == 1 {
		return receipt(store, proof, "/copy", args[0], os.Stdin, os.Stdout, time.Now)
	}
	if mode == "inspect-receipts" && len(args) == 0 {
		return inspectReceipts(os.Stdin, os.Stdout, time.Now())
	}
	if mode == "inspect-copy" && len(args) == 2 {
		return inspectCopy(args[0], args[1])
	}
	if mode == "migrate-latest" && len(args) == 1 {
		return migrateLatest(store, proof, args[0], time.Now())
	}
	if mode == "retention-owner" && len(args) == 0 {
		return compareRetention(false)
	}
	if len(args) == 1 {
		switch mode {
		case "export":
			return exportCopy(store, proof, "/copy", "/run/secrets/recipient", args[0])
		case "unpack":
			return unpackCopy("/copy", "/staging", "/run/secrets/identity", args[0])
		}
	}
	ctx := context.Background()
	if mode == "restore" || mode == "restore-at" {
		incident, err := restoreTime(mode, args, time.Now())
		if err != nil {
			return err
		}
		var p recovery.Point
		if len(args) > 0 {
			p, err = selectedPoint(store, proof, args[0])
		} else {
			p, err = latest(store, proof)
		}
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		if err := restore(ctx, p, incident); err != nil {
			return err
		}
		log.Printf("復元照合済み 行数=%d 写真数=%d 判定基準=%s 取得=%s 完了=%s",
			p.Inventory.Count, len(p.Inventory.Photos), incident.UTC().Format(time.RFC3339Nano),
			p.Captured.UTC().Format(time.RFC3339Nano), p.Completed.UTC().Format(time.RFC3339Nano))
		return nil
	}
	if len(args) != 0 {
		return recovery.ErrIncomplete
	}
	db := database{"postgres", "postgres"}
	owner := mode == "watch-owner" || mode == "capture-owner"
	if owner {
		db = database{"kavalan", "archivist"}
		if mode == "watch-owner" {
			mode = "watch"
		} else {
			mode = "capture"
		}
	}
	if mode != "watch" && mode != "capture" {
		return recovery.ErrIncomplete
	}
	for _, dir := range []string{store, proof} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
			return recovery.ErrManifest
		}
	}
	p, err := latest(store, proof)
	w := new(recovery.Watch)
	if err == nil {
		if _, ok := verifiedDump(store, p); !ok {
			return recovery.ErrDump
		}
		w, err = recovery.ResumeWatch(time.Now(), p)
		if err != nil {
			return err
		}
	} else {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// 空の両ボリュームだけを初回起動とみなす。
		for _, dir := range []string{store, proof} {
			entries, e := os.ReadDir(dir)
			if e != nil || len(entries) != 0 {
				return recovery.ErrManifest
			}
		}
	}
	if mode == "capture" {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		_, err = db.capture(ctx)
		return err
	}
	report(w.Status(time.Now()), nil)
	for {
		_, err := w.Tick(ctx, time.Now, db.capture)
		s := w.Status(time.Now())
		report(s, err)
		time.Sleep(min(time.Minute, max(time.Second, time.Until(s.Next))))
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "inspect-week" {
		if compareRetention(true) != nil {
			fmt.Fprintln(os.Stderr, "週次点検で7日間の復元条件を確認できませんでした。")
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "inspect-owner" {
		h := inspect(store, proof, time.Now(), available)
		fmt.Println(h.report())
		if !h.ok() {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 2 || run(os.Args[1], os.Args[2:]...) != nil {
		log.Fatal("退避または復元を停止しました。保管先と照合記録を確認してください。")
	}
}
