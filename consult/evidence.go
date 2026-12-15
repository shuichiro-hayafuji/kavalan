package consult

// EvidenceRequest は本人が回答の照会条件で内訳を開くときだけ使う。
type EvidenceRequest struct {
	Version string
	Query   Query
}
type EvidenceRow struct {
	Role, Category, Date, Confidence, Reason string
	Yen                                      *int64
	Group                                    int
	Outside                                  bool
}

func (s Snapshot) evidenceRows(in EvidenceRequest) ([]EvidenceRow, error) {
	room := in.Query == (Query{Kind: "room_unknown"})
	if in.Version == "" || (!room && in.Query.Kind != "facts") {
		return nil, ErrCandidate
	}
	if in.Version != s.Version {
		return nil, ErrStale
	}
	if room {
		rows := []EvidenceRow{}
		for _, f := range s.Facts {
			if !s.roomUnknown(f) {
				continue
			}
			role := "入出金"
			if f.Yen != nil && *f.Yen > 0 {
				role = "入金"
			} else if f.Yen != nil && *f.Yen < 0 {
				role = "出金"
			}
			rows = append(rows, EvidenceRow{Role: role, Category: f.Category, Date: f.Date, Confidence: f.Confidence, Reason: "確認待ち", Yen: f.Yen})
		}
		return rows, nil
	}
	r, e := s.Select(in.Query)
	if e != nil {
		return nil, ErrCandidate
	}
	rows := make([]EvidenceRow, 0, len(r.Facts))
	byID := make(map[string]Fact, len(r.Facts))
	for _, f := range r.Facts {
		byID[f.ID] = f
	}
	add := func(id, role string, group int, outside bool) {
		if id == "" {
			return
		}
		f := byID[id]
		rows = append(rows, EvidenceRow{Role: role, Category: f.Category, Date: f.Date, Confidence: f.Confidence, Reason: r.Excluded[id], Yen: f.Yen, Group: group, Outside: outside})
		delete(byID, id)
	}
	for i, link := range r.Links {
		add(link.Scheduled, "予定", i+1, link.CSV == "")
		add(link.CSV, "明細", i+1, link.Scheduled == "")
	}
	for _, f := range r.Facts {
		if _, ok := byID[f.ID]; ok {
			add(f.ID, "入出金", 0, false)
		}
	}
	return rows, nil
}
