package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

// 各行は照合済みの取得時刻と読戻し完了時刻。転送側の成功確認後に独立保管する。
func receipt(archive, witness, folder, key string, body io.Reader, out io.Writer, clock func() time.Time) error {
	p, checked, e := verifyLatest(archive, witness, folder, key, body, clock)
	if e != nil {
		return e
	}
	if checked.Before(p.Completed) {
		return recovery.ErrIncomplete
	}
	_, e = fmt.Fprintln(out, p.Captured.UTC().Format(time.RFC3339Nano), checked.UTC().Format(time.RFC3339Nano))
	return e
}

func inspectReceipts(input io.Reader, out io.Writer, now time.Time) error {
	var times []recovery.Verification
	r := bufio.NewReader(input)
	for {
		line, err := r.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil || len(times) >= 4096 {
			return recovery.ErrIncomplete
		}
		start, end, ok := strings.Cut(string(line[:len(line)-1]), " ")
		at, e1 := time.Parse(time.RFC3339Nano, start)
		done, e2 := time.Parse(time.RFC3339Nano, end)
		if !ok || e1 != nil || e2 != nil || at.UTC().Format(time.RFC3339Nano) != start || done.UTC().Format(time.RFC3339Nano) != end {
			return recovery.ErrIncomplete
		}
		times = append(times, recovery.Verification{Captured: at, Completed: done})
	}
	gaps, e := recovery.VerificationGaps(now, 7*24*time.Hour, times)
	if e != nil {
		return e
	}
	_, e = fmt.Fprintf(out, "読戻し履歴 7日 最初の照合前=%s 照合後の空白=%s\n", gaps.BeforeFirst, gaps.AfterFirst)
	if e != nil {
		return e
	}
	if gaps.BeforeFirst != 0 || gaps.AfterFirst != 0 {
		return recovery.ErrIncomplete
	}
	return nil
}
