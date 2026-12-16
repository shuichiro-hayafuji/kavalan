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
	id, err := p.SaveManifest(store)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(proof, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err = tmp.Write(id[:]); err != nil {
		return err
	}
	if tmp.Sync() != nil || tmp.Close() != nil {
		return recovery.ErrManifest
	}
	if err = os.Rename(tmp.Name(), proof+"/latest"); err != nil {
		return err
	}
	dir, err := os.Open(proof)
	if err != nil {
		return err
	}
	defer dir.Close()
	if dir.Sync() != nil {
		return recovery.ErrManifest
	}
	log.Printf("照合済みの復元点 %x", id)
	return nil
}

func latest() (recovery.Point, error) {
	b, err := os.ReadFile(proof + "/latest")
	if err != nil {
		return recovery.Point{}, err
	}
	if len(b) != 32 {
		return recovery.Point{}, recovery.ErrManifest
	}
	return recovery.LoadManifest(store, recovery.Digest(b))
}

func report(s recovery.BackupStatus, err error) {
	if err != nil || s.Warning || s.Gap || s.Expired {
		log.Printf("バックアップ要確認 失敗=%t 未取得=%t 期限超過=%t 前回超過=%t 期限=%s 次回=%s", err != nil, s.Missing, s.Expired, s.Gap, s.Deadline.UTC(), s.Next.UTC())
	}
}

func run(mode string) error {
	ctx := context.Background()
	if mode == "restore" {
		p, err := latest()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		if err := restore(ctx, p); err != nil {
			return err
		}
		log.Printf("復元照合済み 行数=%d 写真数=%d", p.Inventory.Count, len(p.Inventory.Photos))
		return nil
	}
	db := database{"postgres", "postgres"}
	owner := mode == "watch-owner"
	if owner {
		db = database{"kavalan", "archivist"}
		mode = "watch"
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
	p, err := latest()
	w := new(recovery.Watch)
	if err == nil {
		f, e := os.Open(dumpPath(p.Dump))
		if e != nil {
			return e
		}
		e = p.CheckArchive(p.Completed, f)
		f.Close()
		if e != nil {
			return e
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
	if owner {
		w.EnableSafetySlot()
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
	if len(os.Args) != 2 || run(os.Args[1]) != nil {
		log.Fatal("退避または復元を停止しました。保管先と照合記録を確認してください。")
	}
}
