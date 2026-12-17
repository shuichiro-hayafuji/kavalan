package recovery

import (
	"crypto/sha256"
	"encoding/binary"
	"io"
)

// WriteGeneration は照合済み管理情報の長さ、管理情報、ダンプの順に暗号化先へ送る。
// 呼び出し側は最後まで成功した場合のみ保存する。
func (p Point) WriteGeneration(dst io.Writer, expected Digest, dump io.Reader) error {
	data, err := encodeManifest(p)
	if err != nil || sha256.Sum256(data) != expected {
		return ErrManifest
	}
	if err = binary.Write(dst, binary.BigEndian, uint32(len(data))); err != nil {
		return err
	}
	if _, err = dst.Write(data); err != nil {
		return err
	}
	if dump == nil || !matches(io.TeeReader(dump, dst), p.Dump) {
		return ErrDump
	}
	return nil
}

// ReadGeneration は別保管の識別子で管理情報を検証し、一時領域にダンプを書き出す。
// 最後の認証と照合に失敗した場合、一時ファイルを復元には使用できない。
func ReadGeneration(src io.Reader, expected Digest, staging io.Writer) (Point, error) {
	var size uint32
	if binary.Read(src, binary.BigEndian, &size) != nil || size == 0 || size > maxManifest {
		return Point{}, ErrManifest
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(src, data); err != nil {
		return Point{}, ErrManifest
	}
	p, err := decodeManifest(data, expected)
	if err != nil {
		return Point{}, err
	}
	if !matches(io.TeeReader(src, staging), p.Dump) {
		return Point{}, ErrDump
	}
	return p, nil
}
