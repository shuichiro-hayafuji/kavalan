package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

type coverage struct {
	Points, Photos          int
	DumpBytes               int64
	Unverified, BeforeFirst time.Duration
}

func (c coverage) continuous() bool { return c.Points > 0 && c.Unverified == 0 }

// auditRetention は保管済みの全世代を照合し、保持期間ごとの保護対象を数える。
// 比較中に世代が増えた場合や片側だけにファイルがある場合は再実行する。
func auditRetention(archive, dir string, now time.Time, current map[string]recovery.Digest, space func(string) (uint64, error)) (map[int]coverage, error) {
	for _, path := range []string{archive, dir} {
		free, err := space(path)
		if err != nil || free < reserveBytes {
			return nil, recovery.ErrIncomplete
		}
	}
	latestPath := filepath.Join(dir, "latest")
	id, err := readProof(latestPath)
	if err != nil {
		return nil, err
	}
	latest, err := selectedPoint(archive, dir, fmt.Sprintf("%x", id))
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	expected := map[string]bool{}
	sizes := map[recovery.Digest]int64{}
	var points []recovery.Point
	for _, file := range files {
		if file.Name() == "latest" {
			continue
		}
		key, ok := strings.CutSuffix(file.Name(), ".proof")
		if !ok {
			return nil, recovery.ErrManifest
		}
		p, err := selectedPoint(archive, dir, key)
		if err != nil || p.Captured.After(latest.Captured) {
			return nil, recovery.ErrManifest
		}
		expected[key+".json"] = true
		name := fmt.Sprintf("%x.dump", p.Dump)
		if !expected[name] {
			size, verified := verifiedDump(archive, p)
			if !verified {
				return nil, recovery.ErrDump
			}
			sizes[p.Dump] = size
			expected[name] = true
		}
		points = append(points, p)
	}
	stored, err := os.ReadDir(archive)
	if err != nil || len(stored) != len(expected) {
		return nil, recovery.ErrManifest
	}
	for _, file := range stored {
		if !expected[file.Name()] {
			return nil, recovery.ErrManifest
		}
	}
	if end, e := readProof(latestPath); e != nil || id != end {
		return nil, recovery.ErrManifest
	}
	out := map[int]coverage{}
	for _, days := range []int{recovery.OwnerRetentionDays, 30} {
		keep := time.Duration(days) * 24 * time.Hour
		protected, e := recovery.ProtectedPhotos(now, keep, current, points)
		if e != nil {
			return nil, e
		}
		gap, e := recovery.CoverageGaps(now, keep, points)
		if e != nil {
			return nil, e
		}
		c := coverage{Photos: len(protected), Unverified: gap.BeforeFirst + gap.AfterFirst, BeforeFirst: gap.BeforeFirst}
		counted := map[recovery.Digest]bool{}
		for _, p := range points {
			if now.Sub(p.Captured) <= keep {
				c.Points++
				if !counted[p.Dump] {
					c.DumpBytes += sizes[p.Dump]
					counted[p.Dump] = true
				}
			}
		}
		out[days] = c
	}
	return out, nil
}

func compareRetention(weekly bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	db := database{"kavalan", "archivist"}
	var current map[string]recovery.Digest
	err := db.snapshot(ctx, func(tx pgx.Tx) error {
		inv, err := inventory(ctx, tx)
		if err != nil {
			return err
		}
		if err = inv.CheckPhotos(photos(ctx, tx)); err != nil {
			return err
		}
		current = inv.Photos
		return nil
	})
	if err != nil {
		return err
	}
	result, err := auditRetention(store, proof, time.Now(), current, available)
	if err != nil {
		return err
	}
	if weekly {
		c := result[recovery.OwnerRetentionDays]
		fmt.Printf("保持方針 %d日 最古の退避完了前=%s 完了後の空白=%s\n", recovery.OwnerRetentionDays, c.BeforeFirst, c.Unverified-c.BeforeFirst)
		if !c.continuous() {
			return recovery.ErrIncomplete
		}
		return nil
	}
	for _, days := range []int{recovery.OwnerRetentionDays, 30} {
		c := result[days]
		label := "参考"
		if days == recovery.OwnerRetentionDays {
			label = "保持方針"
		}
		fmt.Printf("%s %d日 復元点=%d 保護対象の写真=%d枚（現用含む・重複除外） 対象ダンプ=%dバイト 削除なし\n", label, days, c.Points, c.Photos, c.DumpBytes)
		fmt.Printf("%s %d日 24時間以内の復元点を確認できない時間=%s\n", label, days, c.Unverified)
	}
	return nil
}
