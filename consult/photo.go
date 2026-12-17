package consult

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

func decodePhoto(data []byte) string {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !domain.ValidPhoto(kind, cfg.Width, cfg.Height) {
		return ""
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return ""
	}
	return "image/" + kind
}

// 同時に展開する画像を一枚に制限する。検証中の家計照会や別端末の記録は止めない。
func (b *Book) savePhoto(d DayChange, decode func([]byte) string) (int, error) {
	if !d.validRequest() {
		return 0, ErrCandidate
	}
	b.photoMu.Lock()
	defer b.photoMu.Unlock()
	digest, id := d.replayDigest()
	b.mu.Lock()
	rev, err := b.daily.check(d, false, digest)
	duplicate := b.daily.hasPhoto(id)
	b.mu.Unlock()
	if err != nil || rev != 0 {
		return rev, err
	}
	if d.Grams != 0 || d.OriginalDate != "" || d.Reflection != nil || d.Goal != nil {
		return 0, ErrCandidate
	}
	if duplicate {
		return 0, ErrConflict
	}
	kind := decode(d.Photo)
	if kind == "" {
		return 0, ErrCandidate
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.commitDay(d, false, digest, PhotoRef{id, kind})
}
