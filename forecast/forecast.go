// Package forecast は照合済みの入出金から日別残高と追加の必要額を計算する。
package forecast

import (
	"fmt"
	"math"
	"time"
)

// Event は未反映の入出金を表す。金額は入金が正、出金が負。空の日付と nil の金額は未確認。
type Event struct {
	ID, Date string
	Yen      *int64
	Budget   bool
}

type Day struct {
	Date                               string
	Closing, DebitFirstGap, Additional int64
	Cumulative                         int64 // 予測開始日から当日までに必要な追加手取りの合計
}

type Period struct {
	Start, End, FirstGap, WorstDate string
	MaxGap, Additional              int64
}

type Report struct {
	Days     []Day
	Periods  []Period
	Excluded map[string]string
}

type totals struct{ in, out, hold, allocation int64 }

func add(a, b int64) (int64, error) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) || a+b == math.MinInt64 {
		return 0, fmt.Errorf("円額の計算範囲を超えました")
	}
	return a + b, nil
}

// Project は両端を含む期間を試算する。期間の初日は1～28日から選ぶ。
// 期間外の行も呼び出し元で追跡できるように除外理由を返す。
func Project(start, end string, anchor int, opening int64, events []Event, withBudget bool) (Report, error) {
	return project(start, end, anchor, opening, events, withBudget, nil)
}

// Hold は支払日を指定していない予算の確保額。実際の引落順序には含めない。
type Hold struct {
	Date string
	Yen  int64
}

func ProjectWithHolds(start, end string, anchor int, opening int64, events []Event, holds []Hold) (Report, error) {
	return project(start, end, anchor, opening, events, true, holds)
}

func project(start, end string, anchor int, opening int64, events []Event, withBudget bool, holds []Hold) (Report, error) {
	from, e1 := time.Parse(time.DateOnly, start)
	to, e2 := time.Parse(time.DateOnly, end)
	if e1 != nil || e2 != nil || from.After(to) || to.After(from.AddDate(1, 0, 0)) || anchor < 1 || anchor > 28 || opening == math.MinInt64 {
		return Report{}, fmt.Errorf("期間、起算日または基準残高が不正です")
	}
	r := Report{Excluded: map[string]string{}}
	seen := map[string]bool{}
	amounts := map[string]totals{}
	for _, h := range holds {
		if _, err := time.Parse(time.DateOnly, h.Date); err != nil || h.Date < start || h.Date > end || h.Yen < 0 {
			return Report{}, fmt.Errorf("予算の確保日または金額が不正です")
		}
		t := amounts[h.Date]
		var err error
		t.hold, err = add(t.hold, h.Yen)
		if err != nil {
			return Report{}, err
		}
		t.allocation = -t.hold
		amounts[h.Date] = t
	}
	for _, e := range events {
		if e.ID == "" || seen[e.ID] {
			return Report{}, fmt.Errorf("明細IDの欠落または重複")
		}
		seen[e.ID] = true
		if e.Date != "" {
			if _, err := time.Parse(time.DateOnly, e.Date); err != nil {
				return Report{}, fmt.Errorf("明細の日付が不正です")
			}
		}
		switch {
		case e.Budget && !withBudget:
			r.Excluded[e.ID] = "予算を除く試算"
		case e.Date == "":
			r.Excluded[e.ID] = "日付未確認"
		case e.Date < start || e.Date > end:
			r.Excluded[e.ID] = "期間外"
		case e.Yen == nil:
			r.Excluded[e.ID] = "金額未確認"
		default:
			t := amounts[e.Date]
			var err error
			if *e.Yen < 0 {
				t.out, err = add(t.out, *e.Yen)
			} else {
				t.in, err = add(t.in, *e.Yen)
			}
			if err != nil {
				return Report{}, err
			}
			// 日別の予算合計には、引落順序から外した確保額も含む。
			if e.Budget {
				t.allocation, err = add(t.allocation, *e.Yen)
				if err != nil {
					return Report{}, err
				}
			}
			amounts[e.Date] = t
		}
	}
	balance, covered := opening, int64(0)
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		date := d.Format(time.DateOnly)
		if d.Equal(from) || d.Day() == anchor {
			r.Periods = append(r.Periods, Period{Start: date})
		}
		p := &r.Periods[len(r.Periods)-1]
		p.End = date
		t := amounts[date]
		low, err := add(balance, t.out)
		if err != nil {
			return Report{}, err
		}
		balance, err = add(low, t.in)
		if err != nil {
			return Report{}, err
		}
		balance, err = add(balance, -t.hold)
		if err != nil {
			return Report{}, err
		}
		day := Day{Date: date, Closing: balance}
		if t.in > 0 && t.out < 0 && low < 0 {
			day.DebitFirstGap = -low
		}
		if balance < 0 {
			gap := -balance
			if p.FirstGap == "" {
				p.FirstGap = date
			}
			if gap > p.MaxGap {
				p.MaxGap, p.WorstDate = gap, date
			}
			// 補填は試算上の累計だけに持ち、基準の残高は変えない。
			if gap > covered {
				day.Additional = gap - covered
				covered = gap
				p.Additional += day.Additional
			}
		}
		day.Cumulative = covered
		r.Days = append(r.Days, day)
	}
	return r, nil
}
