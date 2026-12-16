package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

var ErrFollowingMonth = domain.ErrFollowingMonth

func FollowingMonth(original string, day int) (string, error) {
	return domain.FollowingMonth(original, day)
}
