package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

// 本人の確認後に限り、Releaseから抽出した公開設定と候補を手元で合わせる。
// 出力は本人用APIが自動で読み込まない名前に固定する。
func draft(dir string, public io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(public, 4097))
	var fields []string
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &fields) != nil || len(fields) != 3 || !strings.HasPrefix(fields[0], "https://") {
		return identity.ErrDenied
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return identity.ErrDenied
	}
	name := filepath.Join(dir, "google-subject.candidate")
	before, err := os.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Mode().Perm() != 0600 || before.Size() < 2 || before.Size() > 256 {
		return identity.ErrDenied
	}
	f, err := os.Open(name)
	if err != nil {
		return identity.ErrDenied
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(before, current) || before.Mode() != current.Mode() {
		return identity.ErrDenied
	}
	raw, err := io.ReadAll(io.LimitReader(f, 257))
	if err != nil || int64(len(raw)) != before.Size() || raw[len(raw)-1] != '\n' {
		return identity.ErrDenied
	}
	owner := identity.Owner{Host: strings.TrimPrefix(fields[0], "https://"), WebClient: fields[1], IOSClient: fields[2], Subject: string(raw[:len(raw)-1])}
	if _, err = owner.LedgerID(); err != nil {
		return identity.ErrDenied
	}
	encoded, err := json.Marshal(owner)
	if err != nil || len(encoded) > 4096 {
		return identity.ErrDenied
	}
	return savePrivate(dir, "owner.draft.json", string(encoded))
}
