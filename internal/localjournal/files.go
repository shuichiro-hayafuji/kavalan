// Package localjournal は旧形式の検証・復元用のファイル操作を扱う。
package localjournal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrInvalid = errors.New("保存記録を照合できません。復元状態を確認してください")

func Name(i int) string { return fmt.Sprintf("%012d.kavalan", i) }

// Independent は保存先ごとに本人専用の異なる実ディレクトリを要求する。
func Independent(dirs ...string) error {
	var seen []os.FileInfo
	for _, dir := range dirs {
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return ErrInvalid
		}
		for _, old := range seen {
			if os.SameFile(info, old) {
				return ErrInvalid
			}
		}
		seen = append(seen, info)
	}
	return nil
}

func Empty(dir string) bool {
	files, err := os.ReadDir(dir)
	return err == nil && len(files) == 0
}

func Read(dir string, seq int) ([]byte, error) {
	if err := Independent(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, Name(seq))
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrInvalid
	}
	return os.ReadFile(path)
}

// ファイル全体を同期してから、未使用の連番にだけ公開する。
func Append(dir string, seq int, data []byte) error {
	if err := Independent(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".staging-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Link(f.Name(), filepath.Join(dir, Name(seq))); err != nil {
		return err
	}
	return Sync(dir)
}

func Sync(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func Count(dir string) (int, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".staging-") {
			continue
		}
		n++
		if f.Name() != Name(n) || !f.Type().IsRegular() {
			return 0, ErrInvalid
		}
	}
	return n, nil
}
