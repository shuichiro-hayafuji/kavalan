package application

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type EvidenceRow struct {
	Fact                domain.Fact
	Role, Reason        string
	Group               int
	Outside, TrialDebit bool
}

// Evidence は照合済みの組を先に示し、照合のない行は登録順を保つ。
func (s FactSelection) Evidence() []EvidenceRow {
	rows := make([]EvidenceRow, 0, len(s.Facts))
	byID := make(map[string]domain.Fact, len(s.Facts))
	for _, f := range s.Facts {
		byID[f.ID] = f
	}
	add := func(id, role string, group int, outside bool) {
		f, ok := byID[id]
		if !ok || id == "" {
			return
		}
		rows = append(rows, EvidenceRow{Fact: f, Role: role, Reason: s.Excluded[id], Group: group, Outside: outside})
		delete(byID, id)
	}
	for i, link := range s.Links {
		add(link.Scheduled, "予定", i+1, link.CSV == "")
		add(link.CSV, "明細", i+1, link.Scheduled == "")
	}
	for _, f := range s.Facts {
		add(f.ID, "入出金", 0, false)
	}
	return rows
}

// UnknownEvidence は未確認件数と同じ範囲で、試算に加えた行を示す。
func UnknownEvidence(w domain.Window, entries []domain.Entry, end string, applied map[string]bool) []EvidenceRow {
	rows := []EvidenceRow{}
	for _, f := range entries {
		if !w.UnknownBy(f, end) {
			continue
		}
		role := "入出金"
		if f.Yen != nil && *f.Yen > 0 {
			role = "入金"
		} else if f.Yen != nil && *f.Yen < 0 {
			role = "出金"
		}
		rows = append(rows, EvidenceRow{Fact: f.Fact, Role: role, Reason: "確認待ち", TrialDebit: applied["fact/"+f.ID]})
	}
	return rows
}
