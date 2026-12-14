package consult

import "github.com/shuichiro-hayafuji/kavalan/forecast"

// CashEntry は計算に使った1行、または除外理由を示す。
type CashEntry struct {
	Category, Date, Confidence, Source, Reason string
	Yen                                        *int64
	Budget                                     bool
}

type Overview struct {
	Budgets           []Budget
	Version           string
	Balance           Balance
	Required, Planned forecast.Report
	Entries           []CashEntry
}

// Cashflow は相談用の応答とは別に本人だけが読める根拠を含む。
func (s Snapshot) Cashflow() (Overview, error) {
	base, err := s.base()
	if err != nil {
		return Overview{}, err
	}
	required, err := forecast.Project(s.since(), s.End, s.Anchor, s.Opening, base, false)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Budgets: s.Budgets, Version: s.Version, Balance: basis(s), Required: required, Entries: []CashEntry{}}
	s.explain(required)
	for _, f := range s.Facts {
		o.Entries = append(o.Entries, CashEntry{Category: f.Category, Date: f.Date, Confidence: f.Confidence, Source: s.Evidence[f.ID].Source, Yen: f.Yen, Reason: required.Excluded["fact/"+f.ID]})
	}
	current, err := s.scenario(base, nil, func(b Budget, date string, amount int64) {
		e := CashEntry{Category: b.Category, Date: date, Confidence: "budget", Budget: true, Yen: &amount}
		if date < s.since() || date > s.End {
			e.Reason = "期間外"
		}
		o.Entries = append(o.Entries, e)
	})
	if err != nil {
		return Overview{}, err
	}
	for _, b := range s.Budgets {
		if n, ok := current.Undated[b.ID]; ok {
			amount := -n
			o.Entries = append(o.Entries, CashEntry{Category: b.Category, Confidence: "budget", Budget: true, Yen: &amount, Reason: "支払日未定"})
		}
	}
	o.Planned = current.Forecast
	s.explain(o.Planned)
	return o, nil
}
