package consult

// TrialIncome は家計の版と結び付いた入力候補。照会時点では登録用の操作IDを発行しない。
type TrialIncome struct {
	Version string
	Row     RowReview
}

func (r *Reply) trialIncomeChoice(s Snapshot) {
	if len(r.Funding) != 1 || r.Version != s.Version {
		return
	}
	r.TrialIncome = s.trialIncome(r.Funding[0], "予算相談で試算した副業の手取り")
}

func (s Snapshot) trialIncome(f FundingResult, source string) *TrialIncome {
	if f.Version != s.Version || f.TrialNet == nil || f.HeldTrial != nil || f.AvailableFrom < s.since() || f.AvailableFrom > s.End {
		return nil
	}
	net := *f.TrialNet
	if net <= 0 || net > 999999999 {
		return nil
	}
	id, e := identifier()
	if e != nil {
		return nil
	}
	// 仮の入金除外や別取引の判断は持ち込まず、元の家計に対して重複を調べ直す。
	c := Candidate{
		Fact:     Fact{ID: "manual/" + id, Category: "副業", Date: f.AvailableFrom, Yen: &net, Confidence: "estimated"},
		Evidence: Evidence{Source: source}, Select: true,
	}
	rev, _, _, e := s.inspect(Intake{Version: s.Version, Rows: []Candidate{c}})
	if e != nil || len(rev.Rows) != 1 || rev.Rows[0].Before != nil {
		return nil
	}
	return &TrialIncome{Version: s.Version, Row: rev.Rows[0]}
}
