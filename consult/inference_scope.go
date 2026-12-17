package consult

import (
	"encoding/json"
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
)

// InferenceScope は送信直前に指示と履歴の組み合わせを照合する。
func (t Turn) InferenceScope() application.Scope {
	scope := application.QuestionScope(t.Question, t.DaySkills)
	if scope == application.Finance {
		for _, x := range t.History {
			action, err := parseStep(x.Request)
			if err != nil || action.DayRead != nil || action.Query != nil && !domain.FinanceQuery(action.Query.Kind) {
				return application.Denied
			}
		}
		return scope
	}
	if scope == application.Denied {
		return scope
	}
	if len(t.Previous) > 0 || t.ExpenseAvailable || t.StopAvailable || len(t.History) > len(t.DaySkills) ||
		scope == application.Weekly && len(t.History) > 0 {
		return application.Denied
	}
	seen := map[application.Skill]bool{}
	for _, x := range t.History {
		var op struct{ DayRead application.Skill }
		if json.Unmarshal([]byte(x.Request), &op) != nil || !slices.Contains(t.DaySkills, op.DayRead) || seen[op.DayRead] || x.BudgetGapCounts != nil {
			return application.Denied
		}
		// addRead が生成した照会だけを受け付け、別の操作の混入を防ぐ。
		request, _ := json.Marshal(op)
		if string(request) != x.Request {
			return application.Denied
		}
		seen[op.DayRead] = true
	}
	return scope
}
