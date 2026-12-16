package domain

import (
	"strings"
	"time"
)

func ManagedID(id string) bool {
	return strings.HasPrefix(id, "purchase/") || strings.HasPrefix(id, "series/") || strings.HasPrefix(id, "bill/")
}
func SamePayment(a, b Fact) bool {
	return a.Date != "" && a.Date == b.Date && a.Yen != nil && b.Yen != nil && *a.Yen == *b.Yen
}

func PotentialCSV(f Fact) bool {
	return strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen < 0
}

func ManualDebit(f Fact) bool {
	return !ManagedID(f.ID) && !strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen < 0 && (f.Confidence == "estimated" || f.Confidence == "confirmed")
}

func DebitMatch(csv, plan Fact) bool {
	return PotentialCSV(csv) && SamePayment(csv, plan) && (ManagedID(plan.ID) || csv.Confidence == "confirmed" && ManualDebit(plan))
}

// 銀行の確定入金と、単発・繰り返しの予定を照合する。近い日付でも自動統合しない。
func BankIncome(f Fact) bool {
	return strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen > 0 && f.Confidence == "confirmed"
}
func PlannedIncome(f Fact) bool {
	return (!ManagedID(f.ID) || strings.HasPrefix(f.ID, "series/")) && !strings.HasPrefix(f.ID, "csv/") && f.Date != "" && f.Yen != nil && *f.Yen > 0 && (f.Confidence == "estimated" || f.Confidence == "confirmed")
}
func IncomeMatch(a, b Fact) bool {
	if !BankIncome(a) || !PlannedIncome(b) || a.Category != b.Category && *a.Yen != *b.Yen {
		return false
	}
	day, e := time.Parse(time.DateOnly, a.Date)
	other, err := time.Parse(time.DateOnly, b.Date)
	return e == nil && err == nil && day.Sub(other).Abs() <= 7*24*time.Hour
}

func sameIncomeDay(input, saved Fact) bool {
	return strings.HasPrefix(saved.ID, "series/") && !ManagedID(input.ID) && PlannedIncome(input) && PlannedIncome(saved) &&
		input.Date == saved.Date && strings.TrimSpace(input.Category) == strings.TrimSpace(saved.Category)
}

// Duplicate は個別に照合する予定と、すでに照合した明細を重複警告から除く。
func Duplicate(input, other Fact, linked map[string]string) (match, recurring bool) {
	recurring = sameIncomeDay(input, other)
	if input.ID == other.ID || (!recurring && !SamePayment(other, input)) {
		return false, false
	}
	if linked[input.ID] == other.ID || linked[other.ID] == input.ID ||
		DebitMatch(input, other) || DebitMatch(other, input) || IncomeMatch(input, other) || IncomeMatch(other, input) {
		return false, false
	}
	return true, recurring
}

type SourcedFact struct {
	Fact
	Source   string
	Included bool
}

// Revision は訂正による増減と再取込時の残高反映状況を返す。
func (w Window) Revision(prior, next SourcedFact, hasBalance, bankAtBasis bool) (string, bool, *int64) {
	var delta *int64
	if next.Yen != nil && prior.Yen != nil && (*next.Yen < 0) == (*prior.Yen < 0) {
		n := *next.Yen - *prior.Yen
		delta = &n
	}
	sameAmount := next.Yen == prior.Yen || next.Yen != nil && prior.Yen != nil && *next.Yen == *prior.Yen
	unchanged := sameAmount && next.ID == prior.ID && next.Category == prior.Category && next.Date == prior.Date && next.Confidence == prior.Confidence && next.Source == prior.Source
	// 同じ基準日の再取込ではファイルの古い反映状況で本人の判断を上書きしない。
	if strings.HasPrefix(next.ID, "csv/") && prior.Date == next.Date && prior.Confidence == "confirmed" && next.Confidence == "confirmed" &&
		((w.Rebased && prior.Date == w.Start && !bankAtBasis) || (hasBalance && next.Date <= w.Start && unchanged)) {
		next.Included = prior.Included
	}
	if unchanged && next.Included == prior.Included {
		return "registered", next.Included, delta
	}
	return "updated", next.Included, delta
}
