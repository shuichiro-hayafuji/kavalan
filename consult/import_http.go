package consult

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

type discardRequest struct{ ID string }

func (b *Book) importHTTP(w http.ResponseWriter, r *http.Request, input any, actor application.Authority) {
	limit := int64(512 * 1024)
	if _, ok := input.(*monthlyCardInput); ok {
		limit = 3 << 20
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if d.Decode(input) != nil || d.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	var result any
	var err error
	switch req := input.(type) {
	case *correction:
		result, err = b.correctAs(actor, *req)
	case *EvidenceRequest:
		result, err = b.Snapshot().evidenceRows(*req)
	case *MatchChange:
		result, err = b.ReviewMatch(*req)
	case *monthlyCardInput:
		result, err = b.Snapshot().monthlyCard(*req)
	case *MonthlyInput:
		result, err = b.Snapshot().Monthly(*req)
	case *MonthlyReview:
		result, err = b.ReviewMonthly(*req)
	case *balanceInput:
		result, err = b.Snapshot().balanceCandidate(*req)
	case *basisRequest:
		result, err = b.reviewBasis(*req)
	case *adjustmentInput:
		result, err = b.Snapshot().adjustment(*req)
	case *recurringInput:
		result, err = b.Snapshot().recurring(*req)
	case *ScheduleInput:
		result, err = b.ReviewSchedule(*req)
	case *statementInput:
		result, err = b.statementReview(*req)
	case *CSVInput:
		result, err = b.Snapshot().ParseCSV(*req)
	case *Intake:
		result, err = b.ReviewFacts(*req)
	case *ConfirmImport:
		result, err = b.confirmImport(actor, *req)
	case *discardRequest:
		if actor != application.Owner {
			w.WriteHeader(401)
			return
		}
		if req.ID == "" {
			w.WriteHeader(400)
			return
		}
		b.Discard(req.ID)
		result = struct{}{}
	default:
		w.WriteHeader(400)
		return
	}
	if errors.Is(err, errExtend) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]bool{"ExtensionBlocked": true})
		return
	}
	var problem CSVProblem
	if errors.As(err, &problem) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(422)
		_ = json.NewEncoder(w).Encode(problem)
		return
	}
	switch {
	case errors.Is(err, ErrUnauthorized):
		w.WriteHeader(401)
		return
	case errors.Is(err, ErrConflict), errors.Is(err, ErrStale):
		w.WriteHeader(409)
		return
	case errors.Is(err, ErrCandidate), errors.Is(err, ErrSchedule):
		w.WriteHeader(422)
		return
	case errors.Is(err, ErrLimit):
		w.WriteHeader(429)
		return
	case err != nil:
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
