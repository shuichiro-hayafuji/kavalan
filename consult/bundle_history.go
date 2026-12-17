package consult

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// BundleOrigin は登録時の比較基準。以後の出金には現在の予定だけを使う。
type BundleOrigin struct {
	ID, Name, First string
	Amount          int64
	Parts           []MonthlyPart
}

type BundleMember struct {
	Registered                     *int64 `json:",omitempty"`
	Rule, Original, Category, Last string
	Reused                         bool
}

type BundlePayment = domain.BillPayment
type BundleLine struct {
	Allocation
	Invoices []BundlePayment `json:",omitempty"`
}

type BundleMonth struct {
	Month string
	Total int64
	Delta *int64 `json:",omitempty"`
	Lines []BundleLine
}

type BundleHistory struct {
	ID, Name string
	Original *int64 `json:",omitempty"`
	Members  []BundleMember
	Months   []BundleMonth
}

func (s Snapshot) bundleHistory(data ScheduleData, lines []Allocation, changed []Series) ([]BundleHistory, error) {
	origins := map[string]BundleOrigin{}
	members := map[string]map[string]string{}
	for _, o := range data.Origins {
		origins[o.ID] = o
	}
	register := func(part, rule string) {
		group, _, ok := strings.Cut(part, "-part-")
		if !ok || !strings.HasPrefix(group, "monthly-") || data.Monthly[strings.TrimPrefix(group, "monthly-")] != "continue" {
			return
		}
		if members[group] == nil {
			members[group] = map[string]string{}
		}
		members[group][part] = rule
	}
	rules := map[string]Series{}
	for _, r := range data.Rules {
		rules[r.ID] = r
		register(r.ID, r.ID)
	}
	for _, link := range data.BundleLinks {
		register(link.Part, link.Rule)
	}
	touched := map[string]bool{}
	for _, r := range changed {
		touched[r.ID] = true
	}
	invoices := invoicePayments(data.Bills)
	byRule := map[string][]Allocation{}
	for _, line := range lines {
		id := line.Key[:len(line.Key)-8]
		byRule[id] = append(byRule[id], line)
	}
	start, _ := time.Parse(time.DateOnly, s.since())
	end, _ := time.Parse(time.DateOnly, s.End)
	var out []BundleHistory
	for id, refs := range members {
		relevant := changed == nil
		keys := make([]string, 0, len(refs))
		for part, rule := range refs {
			keys = append(keys, part)
			relevant = relevant || touched[rule] || touched[part]
		}
		if !relevant {
			continue
		}
		slices.Sort(keys)
		origin, known := origins[id]
		item := BundleHistory{ID: id, Name: "合算請求"}
		first, _ := time.Parse(time.DateOnly, origin.First)
		months := map[string]*BundleMonth{}
		if known {
			item.Name = origin.Name
			item.Original = &origin.Amount
			for m := month(start); !m.After(end); m = m.AddDate(0, 1, 0) {
				use := clamped(m, first.Day())
				if use.Before(first) || use.After(end) {
					continue
				}
				key := m.Format("2006-01")
				months[key] = &BundleMonth{Month: key}
			}
		}
		for _, part := range keys {
			ruleID := refs[part]
			r, ok := rules[ruleID]
			if !ok {
				return nil, ErrSchedule
			}
			member := BundleMember{Rule: ruleID, Category: r.Category, Last: r.Last, Reused: part != ruleID}
			n, _ := strconv.Atoi(strings.TrimPrefix(part, id+"-part-"))
			if n > 0 && n <= len(origin.Parts) {
				member.Original = origin.Parts[n-1].Category
				registered := origin.Parts[n-1].Amount
				member.Registered = &registered
			}
			item.Members = append(item.Members, member)
			for _, l := range byRule[ruleID] {
				pending := l.Remaining != 0 && l.Payment >= s.since() || slices.ContainsFunc(invoices[l.Key], func(p BundlePayment) bool { return p.Payment >= s.since() })
				if l.Use[:7] < s.since()[:7] && !pending || known && member.Reused && l.Use[:7] < origin.First[:7] {
					continue
				}
				key := l.Use[:7]
				if months[key] == nil {
					months[key] = &BundleMonth{Month: key}
				}
				row := months[key]
				if l.Yen < 0 && row.Total > math.MaxInt64+l.Yen || l.Yen > 0 && row.Total < math.MinInt64+l.Yen {
					return nil, ErrSchedule
				}
				row.Total -= l.Yen
				row.Lines = append(row.Lines, BundleLine{l, invoices[l.Key]})
			}
		}
		for _, row := range months {
			// 繰越分しか見えない月や、登録時の利用日がまだ対象外の月は比較しない。
			incomplete := row.Month < s.since()[:7] || row.Month == s.End[:7] && clamped(month(end), first.Day()).After(end)
			if known && !incomplete && row.Month >= origin.First[:7] && row.Total >= math.MinInt64+origin.Amount {
				delta := row.Total - origin.Amount
				row.Delta = &delta
			}
			item.Months = append(item.Months, *row)
		}
		slices.SortFunc(item.Months, func(a, b BundleMonth) int { return strings.Compare(a.Month, b.Month) })
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b BundleHistory) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// 利用ごとに、請求に含めた金額を実際の引落予定日順に並べる。
func invoicePayments(bills []Bill) map[string][]BundlePayment {
	invoices := map[string][]BundlePayment{}
	for _, bill := range bills {
		for key, amount := range bill.Included {
			if amount > 0 {
				invoices[key] = append(invoices[key], BundlePayment{Payment: bill.Payment, Amount: amount, Confirmed: bill.Confirmed})
			}
		}
	}
	for _, rows := range invoices {
		slices.SortFunc(rows, func(a, b BundlePayment) int { return strings.Compare(a.Payment, b.Payment) })
	}
	return invoices
}
