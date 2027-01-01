package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

const reserveBytes = 1 << 30

type health struct {
	state                         string
	captured, completed, deadline time.Time
	low, unknown                  bool
	headroom                      string
}

func available(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	if st.Bsize <= 0 || uint64(st.Bavail) > math.MaxUint64/uint64(st.Bsize) {
		return 0, recovery.ErrIncomplete
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

func inspect(archive, dir string, now time.Time, space func(string) (uint64, error)) health {
	h := health{state: "照合失敗", headroom: "未確認"}
	var archiveFree uint64
	var measured bool
	for _, path := range []string{archive, dir} {
		size, err := space(path)
		if err != nil {
			h.unknown = true
			continue
		}
		if path == archive {
			archiveFree, measured = size, true
		}
		if size < reserveBytes {
			h.low = true
		}
	}
	p, err := latest(archive, dir)
	if errors.Is(err, os.ErrNotExist) {
		for _, path := range []string{archive, dir} {
			files, e := os.ReadDir(path)
			if e != nil || len(files) > 0 {
				return h
			}
		}
		h.state = "未作成"
		return h
	}
	if err != nil {
		return h
	}
	w, err := recovery.ResumeWatch(now, p)
	if err != nil {
		return h
	}
	size, ok := verifiedDump(archive, p)
	if !ok || size < 0 {
		return h
	}
	// 同じ内容でも、公開前に退避先で一世代分の一時ファイルを作る。
	if measured {
		h.headroom = "不足"
		if archiveFree >= reserveBytes && archiveFree-reserveBytes >= uint64(size) {
			h.headroom = "確保"
		}
	}
	w.EnableSafetySlot()
	state := w.Status(now)
	h.captured, h.completed, h.deadline = p.Captured, p.Completed, state.Deadline
	switch {
	case state.Expired:
		h.state = "期限超過"
	case state.Warning:
		h.state = "更新要確認"
	default:
		h.state = "正常"
	}
	return h
}

func (h health) report() string {
	text := fmt.Sprintf("復元点=%s 空き容量不足=%t 容量不明=%t 同容量の退避後の予備領域=%s", h.state, h.low, h.unknown, h.headroom)
	if !h.captured.IsZero() {
		jst := time.FixedZone("JST", 9*60*60)
		text += fmt.Sprintf(" 取得=%s 完了=%s 期限=%s", h.captured.In(jst).Format(time.RFC3339), h.completed.In(jst).Format(time.RFC3339), h.deadline.In(jst).Format(time.RFC3339))
	}
	return text
}
func (h health) ok() bool {
	return h.state == "正常" && h.headroom == "確保" && !h.low && !h.unknown
}

func verifiedDump(archive string, p recovery.Point) (int64, bool) {
	path := filepath.Join(archive, fmt.Sprintf("%x.dump", p.Dump))
	file, err := openPrivate(path)
	if err != nil {
		return 0, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || p.CheckArchive(p.Completed, file) != nil {
		return 0, false
	}
	return info.Size(), true
}
