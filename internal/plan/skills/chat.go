package skills

import "github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"

// Chat は相談側が許可した照会に対応する指示だけを返す。
func Chat(scope application.Scope) (string, bool) {
	switch scope {
	case application.Finance:
		return finance, true
	case application.Daily, application.Weekly:
		return daily, true
	default:
		return "", false
	}
}
