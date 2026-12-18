package recovery

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const maxManifest = 16 << 20

var ErrManifest = errors.New("復元点の管理情報を確認できません")

type manifest struct {
	Version int
	Point   Point
}

func encodeManifest(p Point) ([]byte, error) {
	p.Captured, p.Completed = p.Captured.UTC(), p.Completed.UTC()
	if !p.completeAt(p.Completed) || p.Completed.IsZero() {
		return nil, ErrManifest
	}
	for id, hash := range p.Inventory.Photos {
		if id == "" || !utf8.ValidString(id) || hash == (Digest{}) {
			return nil, ErrManifest
		}
	}
	data, err := json.Marshal(manifest{1, p})
	if err != nil || len(data) > maxManifest {
		return nil, ErrManifest
	}
	return data, nil
}

func privateDir(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && info.Mode().Perm()&0077 == 0
}

func manifestPath(dir string, id Digest) string {
	return filepath.Join(dir, hex.EncodeToString(id[:])+".json")
}

// MatchesManifest は管理情報を保存せずに、既存世代の再試行かを判定する。
func (p Point) MatchesManifest(expected Digest) bool {
	data, err := encodeManifest(p)
	return err == nil && sha256.Sum256(data) == expected
}

// SaveManifest は専用ディレクトリ内で書き込みを終えたファイルだけを公開する。
// 呼び出し側は返されたハッシュを別の信頼できる場所に保存する。
func (p Point) SaveManifest(dir string) (Digest, error) {
	data, err := encodeManifest(p)
	if err != nil || !privateDir(dir) {
		return Digest{}, ErrManifest
	}
	id := sha256.Sum256(data)
	f, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return Digest{}, ErrManifest
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return Digest{}, ErrManifest
	}
	if err = os.Link(f.Name(), manifestPath(dir, id)); err != nil && !os.IsExist(err) {
		return Digest{}, ErrManifest
	}
	d, err := os.Open(dir)
	if err != nil {
		return Digest{}, ErrManifest
	}
	defer d.Close()
	if d.Sync() != nil {
		return Digest{}, ErrManifest
	}
	if _, err = LoadManifest(dir, id); err != nil {
		return Digest{}, err
	}
	return id, nil
}

// LoadManifest は指定された世代だけを検証する。別の世代への自動切り替えはしない。
func LoadManifest(dir string, expected Digest) (Point, error) {
	if !privateDir(dir) {
		return Point{}, ErrManifest
	}
	path := manifestPath(dir, expected)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > maxManifest {
		return Point{}, ErrManifest
	}
	f, err := os.Open(path)
	if err != nil {
		return Point{}, ErrManifest
	}
	defer f.Close()
	if current, err := f.Stat(); err != nil || !os.SameFile(info, current) {
		return Point{}, ErrManifest
	}
	data, err := io.ReadAll(io.LimitReader(f, maxManifest+1))
	if err != nil || len(data) > maxManifest {
		return Point{}, ErrManifest
	}
	return decodeManifest(data, expected)
}

func decodeManifest(data []byte, expected Digest) (Point, error) {
	if sha256.Sum256(data) != expected {
		return Point{}, ErrManifest
	}
	var m manifest
	if json.Unmarshal(data, &m) != nil || m.Version != 1 {
		return Point{}, ErrManifest
	}
	canonical, err := encodeManifest(m.Point)
	if err != nil || !bytes.Equal(data, canonical) {
		return Point{}, ErrManifest
	}
	return m.Point, nil
}
