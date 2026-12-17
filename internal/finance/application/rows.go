package application

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Candidate struct {
	// 基準日当日の銀行明細について本人が選んだ反映状況。
	BasisChoice string `json:",omitempty"`
	Fact        Fact
	Evidence    Evidence
	Select      bool
	// 重複候補とは別取引であることを本人が確認した場合に限る。
	IncomeToken string `json:",omitempty"`
	Distinct    bool
}
type RowReview struct {
	PendingKey      string                 `json:",omitempty"`
	RemovalImpact   *int64                 `json:",omitempty"`
	RemovalReason   string                 `json:",omitempty"`
	NewlyCounted    *int64                 `json:",omitempty"`
	RecurringIncome []RecurringIncomeMatch `json:",omitempty"`
	AmountDelta     *int64                 `json:",omitempty"`
	Status          string
	Before          *Fact
	BeforeEvidence  Evidence
	Candidate       Candidate
	Matches         []string
}

// 単発を後から入力する場合も、同日・同費目の継続入金は金額差を示して確認する。
type RecurringIncomeMatch struct {
	Yen, Delta       int64
	Included, Linked bool
}

func (r *RowReview) checkIncomeChoice(version string) error {
	if len(r.RecurringIncome) == 0 {
		if r.Candidate.IncomeToken != "" {
			r.Candidate.Distinct = false
		}
		r.Candidate.IncomeToken = ""
		return nil
	}
	// 版・入力・照合先を変えた場合に以前の別取引確認を引き継がない。
	c := &r.Candidate
	data, err := json.Marshal([]any{version, c.Fact, c.Evidence.Included, r.Matches, r.RecurringIncome})
	if err != nil {
		return err
	}
	token := fmt.Sprintf("%x", sha256.Sum256(data))
	if token != c.IncomeToken {
		c.Distinct = false
	}
	c.IncomeToken = token
	return nil
}

// ReviewRows は取込元にかかわらず、選択済みの行を順番に仮反映して後続行の重複を判定する。
func (s *Reconciliation) ReviewRows(rows []Candidate, version string, window domain.Window, hasBalance bool, basisDay string) ([]RowReview, map[string]bool, bool, error) {
	var reviews []RowReview
	index := map[string]int{}
	for i, f := range s.Facts {
		index[f.ID] = i
	}
	seen := map[string]bool{}
	touched := map[string]bool{}
	blocked := false
	incomeCount := 0
	for _, row := range rows {
		f := row.Fact
		if domain.ManagedID(f.ID) || strings.TrimSpace(f.ID) == "" || seen[f.ID] || strings.TrimSpace(f.Category) == "" {
			return nil, nil, false, ErrCandidate
		}
		seen[f.ID] = true
		bankAtBasis := basisDay != "" && strings.HasPrefix(f.ID, "csv/") && strings.HasPrefix(row.Evidence.Source, "bank/") && f.Confidence == "confirmed" && f.Date == basisDay
		if row.BasisChoice != "" {
			if !bankAtBasis || (row.BasisChoice != "included" && row.BasisChoice != "pending") {
				return nil, nil, false, ErrCandidate
			}
			row.Evidence.Included = row.BasisChoice == "included"
		}
		r := RowReview{Candidate: row, Status: "new"}
		i, exists := index[f.ID]
		if exists {
			prior := s.Facts[i]
			r.Before = &prior
			r.BeforeEvidence = s.Evidence[f.ID]
			r.Status, row.Evidence.Included, r.AmountDelta = window.Revision(
				domain.SourcedFact{Fact: prior, Source: r.BeforeEvidence.Source, Included: r.BeforeEvidence.Included},
				domain.SourcedFact{Fact: f, Source: row.Evidence.Source, Included: row.Evidence.Included},
				hasBalance, bankAtBasis)
			r.Candidate = row
		}
		if r.Status != "registered" {
			if row.Select && bankAtBasis && row.BasisChoice == "" {
				return nil, nil, false, ErrCandidate
			}
			for _, other := range s.Facts {
				match, recurring := domain.Duplicate(f, other, s.Linked)
				if !match {
					continue
				}
				if recurring {
					incomeCount++
					if incomeCount > 1000 {
						return nil, nil, false, ErrLimit
					}
					r.RecurringIncome = append(r.RecurringIncome, RecurringIncomeMatch{Yen: *other.Yen, Delta: *f.Yen - *other.Yen, Included: s.Evidence[other.ID].Included, Linked: s.Linked[other.ID] != ""})
				}
				r.Matches = append(r.Matches, other.ID)
			}
			if err := r.checkIncomeChoice(version); err != nil {
				return nil, nil, false, err
			}
			if len(r.Matches) > 0 && !r.Candidate.Distinct || strings.TrimSpace(row.Evidence.Source) == "" || f.Confidence != "unknown" && (f.Yen == nil || f.Date == "") {
				r.Status = "review"
			}
		}
		reviews = append(reviews, r)
		if !row.Select || r.Status == "registered" {
			continue
		}
		if r.Status == "review" {
			blocked = true
			continue
		}
		if exists {
			s.Facts[i] = f
		} else {
			s.Facts = append(s.Facts, f)
		}
		if s.Evidence == nil {
			s.Evidence = map[string]Evidence{}
		}
		s.Evidence[f.ID] = row.Evidence
		touched[f.ID] = true

	}
	return reviews, touched, blocked, nil
}
