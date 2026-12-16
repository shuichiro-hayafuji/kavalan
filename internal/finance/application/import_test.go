package application

import "testing"

func TestPendingResolve(t *testing.T) {
	var pending Pending[int]
	if err := pending.Stage("one", 2); err != nil {
		t.Fatal(err)
	}
	if err := pending.Stage("one", 3); err != ErrConflict {
		t.Fatal(err)
	}
	c := Confirmation{"one", "v1", "op"}
	for _, prior := range []*Confirmation{nil, &c} {
		if _, _, err := pending.Resolve(ReadOnly, c, "v1", false, prior); err != ErrUnauthorized {
			t.Fatal(err)
		}
	}
	if _, _, err := pending.Resolve(Owner, c, "v2", false, nil); err != ErrStale {
		t.Fatal(err)
	}
	if _, _, err := pending.Resolve(Owner, c, "v1", true, nil); err != ErrConflict {
		t.Fatal(err)
	}
	if v, replay, err := pending.Resolve(Owner, c, "v1", false, nil); err != nil || replay || v != 2 {
		t.Fatal(v, replay, err)
	}
	pending.Discard(c.ID)
	if _, _, err := pending.Resolve(Owner, c, "v1", false, nil); err != ErrCandidate {
		t.Fatal(err)
	}
	if _, replay, err := pending.Resolve(Owner, c, "v2", false, &c); err != nil || !replay {
		t.Fatal(err)
	}
	d := c
	d.ID = "other"
	if _, _, err := pending.Resolve(Owner, d, "v2", false, &c); err != ErrConflict {
		t.Fatal(err)
	}
}
