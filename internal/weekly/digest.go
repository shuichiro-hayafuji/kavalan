package weekly

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

func decisions(b *consult.Book, q *msgraph.Queue) application.Decisions {
	return application.Decisions{ReadChoices: q.Choices, UpdateRule: q.UpdateWeekRule, WithBudgets: b.WithActivityBudgets, WithPlans: q.WeekDecision, Digest: decisionDigest}
}

func decisionDigest(e application.DecisionEvidence) (string, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return "", msgraph.ErrJournal
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}
