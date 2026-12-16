package application

import (
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// ForecastWindow は明細や残高を含まない、取り込み対象の版と予測期間。
type ForecastWindow struct {
	Version, Start, End string
}

// FactIntent は説明から抽出した一件の入力意図。本人が対象を選ぶまでIDは付けない。
type FactIntent struct {
	// 元の日付を省いた翌月指定。0なら変更前と同じ日を使う。
	NextMonthDay                 *int
	NetIncome, DebitOnly         bool
	Category, OriginalDate, Date string
	Yen                          *int64
	Update, Confirm              bool
}

func (intent FactIntent) valid(target string) bool {
	if intent.DebitOnly && (!intent.Update || intent.Confirm || intent.NetIncome || intent.Yen != nil) {
		return false
	}
	if intent.NextMonthDay != nil && (!intent.Update || intent.Confirm || intent.NetIncome || intent.Yen != nil || intent.Date != "" || intent.OriginalDate != "" || *intent.NextMonthDay < 0 || *intent.NextMonthDay > 31) {
		return false
	}
	if intent.Confirm && (!intent.Update || intent.OriginalDate == "") {
		return false
	}
	if strings.TrimSpace(intent.Category) == "" || !intent.Update && (target != "" || intent.OriginalDate != "") || intent.Update && !intent.Confirm && intent.Date == "" && intent.Yen == nil && intent.NextMonthDay == nil {
		return false
	}
	for _, d := range []string{intent.OriginalDate, intent.Date} {
		if d != "" {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				return false
			}
		}
	}
	return true
}

func (intent FactIntent) matches(row domain.Entry, target string) bool {
	if intent.DebitOnly && (row.Yen == nil || *row.Yen >= 0) {
		return false
	}
	if intent.Confirm && row.Confidence != "estimated" {
		return false
	}
	if domain.ManagedID(row.ID) || row.Included || row.Linked || strings.HasPrefix(row.ID, "csv/") && row.Confidence == "confirmed" {
		return false
	}
	if row.Category != intent.Category || intent.OriginalDate != "" && intent.OriginalDate != row.Date || target != "" && row.ID != target {
		return false
	}
	return true
}

// Resolve は新規予定か一意の訂正案を返す。対象が複数なら元の候補だけを返す。
// 新規IDの発行や保存は行わない。
func (intent FactIntent) Resolve(entries []domain.Entry, target, since, end string) (domain.Fact, []domain.Fact, error) {
	if !intent.valid(target) {
		return domain.Fact{}, nil, ErrCandidate
	}
	var f domain.Fact
	var options []domain.Fact
	if intent.Update {
		for _, row := range entries {
			if !intent.matches(row, target) {
				continue
			}
			if intent.NextMonthDay != nil {
				if row.Date < since || row.Date > end || row.Date == "" {
					continue
				}
				// 一部の月だけを除くと別の予定を一意の候補と誤認するため、元の日付を求める。
				date, err := domain.FollowingMonth(row.Date, *intent.NextMonthDay)
				if err != nil {
					return domain.Fact{}, nil, err
				}
				intent.Date = date
			}
			options = append(options, row.Fact)
		}
		if len(options) == 0 {
			return domain.Fact{}, nil, ErrCandidate
		}
		if len(options) > 1 {
			return domain.Fact{}, options, nil
		}
		f = options[0]

		if intent.Yen != nil && f.Yen != nil && (*intent.Yen < 0) != (*f.Yen < 0) {
			return domain.Fact{}, nil, ErrCandidate
		}
	} else {
		f.Category = intent.Category
	}
	before := f
	if intent.Date != "" {
		f.Date = intent.Date
	}
	if intent.Yen != nil {
		f.Yen = intent.Yen
	}
	f.Confidence = "estimated"
	if intent.Confirm {
		f.Confidence = "confirmed"
	}
	if f.Yen == nil || f.Date == "" {
		f.Confidence = "unknown"
	}
	if intent.Update && !intent.Confirm {
		if before.Date == f.Date && (before.Yen == f.Yen || before.Yen != nil && f.Yen != nil && *before.Yen == *f.Yen) {
			return domain.Fact{}, nil, ErrCandidate
		}
	}
	if intent.NetIncome && (intent.Update != intent.Confirm || f.Yen == nil || *f.Yen <= 0) {
		return domain.Fact{}, nil, ErrCandidate
	}
	return f, nil, nil
}
