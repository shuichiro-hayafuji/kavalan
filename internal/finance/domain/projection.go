package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type Fact struct {
	ID, Category, Date string
	Yen                *int64
	Confidence         string
}

type Budget struct {
	ID, Category, Start, End string
	Limit, Spent             int64
	// daily は残り期間に均等配分、dated は指定日に一括、hold は期首に確保、unknown は未配分。
	Mode, Payment string
}

type Change struct {
	ID    string
	Limit *int64
}

var ErrChange = errors.New("予算の変更指定が不正です")

func Dates(start, end string) (time.Time, time.Time, error) {
	a, ea := time.Parse(time.DateOnly, start)
	b, eb := time.Parse(time.DateOnly, end)
	if ea != nil || eb != nil || a.After(b) || b.After(a.AddDate(1, 0, 0)) {
		return a, b, errors.New("期間が不正です")
	}
	return a, b, nil
}

type Entry struct {
	Fact
	Included, Linked bool
}

type Window struct {
	Start, End string
	Anchor     int
	Opening    int64
	Rebased    bool
}

func Events(entries []Entry) ([]forecast.Event, error) {
	seen := map[string]bool{}
	events := make([]forecast.Event, 0, len(entries))
	for _, f := range entries {
		if seen[f.ID] || f.ID == "" || f.Category == "" {
			return nil, errors.New("入出金の識別情報がありません")
		}
		seen[f.ID] = true
		switch f.Confidence {
		case "confirmed", "estimated":
			if f.Yen == nil || f.Date == "" {
				return nil, errors.New("金額または日付が未確認です")
			}
		case "unknown":
			// 日付と金額が揃っていても、確認待ちの候補は残高に含めない。
			if f.Date != "" {
				f.Yen = nil
			}
		default:
			return nil, errors.New("確度が不正です")
		}
		if f.Included || f.Linked {
			continue
		}
		events = append(events, forecast.Event{ID: "fact/" + f.ID, Date: f.Date, Yen: f.Yen})
	}
	return events, nil
}

type Allocation struct {
	Events  []forecast.Event
	Holds   []forecast.Hold
	Undated map[string]int64
}

func (w Window) Allocate(budgets []Budget, changes []Change, record func(Budget, string, int64)) (Allocation, error) {
	limits := map[string]int64{}
	for _, c := range changes {
		_, dup := limits[c.ID]
		if dup || c.Limit == nil || *c.Limit < 0 {
			return Allocation{}, ErrChange
		}
		limits[c.ID] = *c.Limit
	}
	var events []forecast.Event
	var holds []forecast.Hold
	undated := map[string]int64{}
	seen := map[string]bool{}
	for _, b := range budgets {
		from, to, err := Dates(b.Start, b.End)
		if err != nil || b.ID == "" || seen[b.ID] || b.Category == "" || b.Limit < 0 || b.Spent < 0 {
			return Allocation{}, errors.New("予算の入力が不正です")
		}
		seen[b.ID] = true
		if n, ok := limits[b.ID]; ok {
			if b.End < w.Start || b.Start > w.End || n < b.Spent || (b.Mode == "dated" && b.Payment < w.Start && !w.Rebased) {
				return Allocation{}, ErrChange
			}
			b.Limit = n
			delete(limits, b.ID)
		}
		remaining := max(b.Limit-b.Spent, 0)
		post := func(date string, n int64) {
			if n == 0 {
				return
			}
			if record != nil {
				record(b, date, -n)
			}
			v := -n
			events = append(events, forecast.Event{ID: fmt.Sprintf("budget/%s/%s", b.ID, date), Date: date, Yen: &v, Budget: true})
		}
		switch b.Mode {
		case "hold":
			if b.Payment != "" {
				return Allocation{}, errors.New("確保する予算に支払日は指定できません")
			}
			if remaining > 0 && b.End >= w.Start && b.Start <= w.End {
				date := max(b.Start, w.Start)
				holds = append(holds, forecast.Hold{Date: date, Yen: remaining})
				if record != nil {
					record(b, date, -remaining)
				}
			}
		case "dated":
			if _, e := time.Parse(time.DateOnly, b.Payment); e != nil || b.Payment < b.Start {
				return Allocation{}, errors.New("支払日が不正です")
			}
			payment := b.Payment
			if w.Rebased && payment < w.Start && b.End >= w.Start {
				payment = w.Start
			}
			post(payment, remaining)
		case "daily":
			if b.Payment != "" {
				return Allocation{}, errors.New("日割りと支払日が重複しています")
			}
			if b.End < w.Start || b.Start > w.End {
				continue
			}
			if b.Start < w.Start {
				from, _ = time.Parse(time.DateOnly, w.Start)
			}
			DistributeDaily(from, to, remaining, post)
		case "unknown":
			if b.Payment != "" {
				return Allocation{}, errors.New("未配分の支払日が指定されています")
			}
			if b.Start <= w.End && b.End >= w.Start && remaining > 0 {
				undated[b.ID] = remaining
			}
		default:
			return Allocation{}, errors.New("配分方法が不正です")
		}
	}
	if len(limits) > 0 {
		return Allocation{}, ErrChange
	}

	return Allocation{Events: events, Holds: holds, Undated: undated}, nil
}
func (w Window) Explain(entries []Entry, r forecast.Report) {
	for _, f := range entries {
		if f.Linked {
			r.Excluded["fact/"+f.ID] = "CSVの入出金と照合済み"
			continue
		}
		if f.Included {
			r.Excluded["fact/"+f.ID] = "基準残高に反映済み"
			continue
		}
		if f.Confidence == "unknown" && f.Yen != nil && f.Date >= w.Start && f.Date <= w.End {
			r.Excluded["fact/"+f.ID] = "確認待ち"
		}
	}
}

// DistributeDaily は日付の早い順に端数を1円ずつ配る。残額がない日も呼び出し元に渡す。
func DistributeDaily(from, to time.Time, remaining int64, post func(string, int64)) {
	days := int64(to.Sub(from)/(24*time.Hour)) + 1
	for i := int64(0); i < days; i++ {
		n := remaining / days
		if i < remaining%days {
			n++
		}
		post(from.AddDate(0, 0, int(i)).Format(time.DateOnly), n)
	}
}
