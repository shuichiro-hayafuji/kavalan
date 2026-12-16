package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"

func splitTopic(question string) (string, bool) { return domain.SplitTopic(question) }
