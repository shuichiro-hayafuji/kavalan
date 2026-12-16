package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestAdoptionAuthority(t *testing.T) {
	c := Choice{"thread", "v", "op", 1, 1}
	other := c
	other.Number++
	for _, tc := range []struct {
		actor    Authority
		current  string
		occupied bool
		prior    *Choice
		replay   bool
		want     error
	}{
		{ReadOnly, "v", false, nil, false, ErrUnauthorized},
		{ReadOnly, "v", false, &c, false, ErrUnauthorized},
		{Owner, "v", false, nil, false, nil},
		{Owner, "later", false, nil, false, ErrStale},
		{Owner, "later", false, &c, true, nil},
		{Owner, "v", false, &other, false, ErrConflict},
		{Owner, "v", true, nil, false, ErrConflict},
	} {
		if replay, err := c.Authorize(tc.actor, tc.current, tc.occupied, tc.prior); err != tc.want || replay != tc.replay {
			t.Fatal(tc, err, replay)
		}
	}
	if c.CheckAnswer("v", 1, true) != nil || c.CheckAnswer("v", 2, true) != ErrStale || c.CheckAnswer("v", 1, false) != ErrStale || c.CheckAnswer("old", 1, true) != ErrStale {
		t.Fatal("answer")
	}
	c.Number = 0
	if _, err := c.Authorize(Owner, "v", false, nil); err != domain.ErrChange {
		t.Fatal("number")
	}
}
