package consult

import (
	"strings"
	"time"
)

// TrialDraft は家計の版と結び付いた入力候補。照会時点では登録用の操作IDを発行しない。
type TrialDraft struct {
	Version string
	Row     RowReview
}

type TrialIncome = TrialDraft

func (r *Reply) trialIncomeChoice(s Snapshot) {
	if len(r.Funding) != 1 || r.Version != s.Version {
		return
	}
	r.DelayIncome = s.delayIncome(r.Funding[0])
	r.TrialIncome = s.trialIncome(r.Funding[0], "予算相談で試算した副業の手取り")
}

func (s Snapshot) trialIncome(f FundingResult, source string) *TrialIncome {
	if f.Through != "" && f.AvailableFrom > f.Through {
		return nil
	}
	if f.Version != s.Version || f.TrialNet == nil || f.HeldTrial != nil || f.AvailableFrom < s.since() || f.AvailableFrom > s.End {
		return nil
	}
	net := *f.TrialNet
	if net <= 0 || net > 999999999 {
		return nil
	}
	return s.trialDraft("副業", f.AvailableFrom, net, source)
}

func (s Snapshot) trialDraft(category, day string, amount int64, source string) *TrialDraft {
	id, e := identifier()
	if e != nil {
		return nil
	}
	// 仮の入金除外や別取引の判断は持ち込まず、元の家計に対して重複を調べ直す。
	c := Candidate{
		Fact:     Fact{ID: "manual/" + id, Category: category, Date: day, Yen: &amount, Confidence: "estimated"},
		Evidence: Evidence{Source: source}, Select: true,
	}
	rev, _, _, e := s.inspect(Intake{Version: s.Version, Rows: []Candidate{c}})
	if e != nil || len(rev.Rows) != 1 || rev.Rows[0].Before != nil {
		return nil
	}
	return &TrialDraft{Version: s.Version, Row: rev.Rows[0]}
}

// 延期対象が単発の見込み入金一件に絞れる場合だけ、元のIDで変更を照合する。
func (s Snapshot) delayIncome(f FundingResult) *TrialIncome {
	if f.Version != s.Version || len(f.Delays) != 1 {
		return nil
	}
	d := f.Delays[0]
	if d.Exclude || d.Date <= d.Original || d.Date > s.End || managedID(d.FactID) || strings.HasPrefix(d.FactID, "csv/") {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
		return nil
	}
	for _, prior := range s.estimatedIncome(d.Original, d.Original, d.Category) {
		if prior.ID != d.FactID || prior.Category != d.Category {
			continue
		}
		c := Candidate{Fact: prior, Evidence: s.Evidence[prior.ID], Select: true}
		c.Fact.Date = d.Date
		if strings.TrimSpace(c.Evidence.Source) == "" {
			c.Evidence.Source = "入金日の延期試算"
		}
		rev, _, _, err := s.inspect(Intake{Version: s.Version, Rows: []Candidate{c}})
		if err != nil || len(rev.Rows) != 1 || rev.Rows[0].Before == nil {
			return nil
		}
		return &TrialIncome{Version: s.Version, Row: rev.Rows[0]}
	}
	return nil
}
