// Package portable は本人用DBの一世代を別保管するための暗号化コピーを扱う。
package portable

import (
	"errors"
	"io"

	"filippo.io/age"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

var ErrCopy = errors.New("暗号化コピーの鍵、世代、内容を確認してください")

func encrypt(out io.Writer, public *age.X25519Recipient, id recovery.Digest, p recovery.Point, dump io.Reader) error {
	if public == nil {
		return ErrCopy
	}
	w, err := age.Encrypt(out, public)
	if err != nil || p.WriteGeneration(w, id, dump) != nil || w.Close() != nil {
		return ErrCopy
	}
	return nil
}

func decrypt(in io.Reader, secret *age.X25519Identity, id recovery.Digest, staging io.Writer) (recovery.Point, error) {
	if secret == nil {
		return recovery.Point{}, ErrCopy
	}
	r, err := age.Decrypt(in, secret)
	if err != nil {
		return recovery.Point{}, ErrCopy
	}
	p, err := recovery.ReadGeneration(r, id, staging)
	if err != nil {
		return recovery.Point{}, ErrCopy
	}
	return p, nil
}
