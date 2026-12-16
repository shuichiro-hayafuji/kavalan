package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// d295c5c の90回の操作と照合する。採番された版を除く。
func TestAdoptionParity(t *testing.T) {
	h := sha256.New()
	for number := -1; number <= 3; number++ {
		for _, revision := range []uint64{0, 1, 2} {
			for _, version := range []string{"v1", "old"} {
				b, _, c := appFixture(t)
				c.Number, c.Revision, c.Version = number, revision, version
				for i := 0; i < 3; i++ {
					if i == 2 {
						c.Number++
					}
					a, err := b.Adopt(c)
					s := b.Snapshot()
					a.Version, s.Version = "", ""
					if e := json.NewEncoder(h).Encode([]any{fmt.Sprint(err), a, s}); e != nil {
						t.Fatal(e)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "b9a55eaf1bb1bc5353657742132d7c5039d44c6989dee2ec679e1d50d8483a41" {
		t.Fatal(got)
	}
}

func TestReadOnlyAdoption(t *testing.T) {
	b, _, c := appFixture(t)
	before := b.Snapshot()
	if _, err := b.adopt(application.ReadOnly, c); err != ErrUnauthorized || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal(err)
	}
	if _, err := b.Adopt(c); err != nil {
		t.Fatal(err)
	}
	if _, err := b.adopt(application.ReadOnly, c); err != ErrUnauthorized {
		t.Fatal(err)
	}
}
