package consult

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

type InvoiceSource struct{ Service, Alias, Payment string }
type invoiceTarget struct {
	Card               string
	New, ExistingMonth bool
}
type invoicePreview struct {
	statement.Invoice
	statementTrace
	Targets   []invoiceTarget
	Preferred string
}

var invoiceAlias = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")

func (src InvoiceSource) monthKey() string { return src.key() + "/" + src.Payment[:7] }
func (src InvoiceSource) key() string      { return src.Service + "/" + src.Alias }

// 同じ別名の取り込み済み請求を別カードに複製しない。別会社に割り当てた登録名も除く。
func (s ScheduleData) targets(src InvoiceSource) ([]invoiceTarget, string) {
	if len(src.Payment) != 10 {
		return nil, ""
	}
	if fixed := s.InvoiceCards[src.monthKey()]; fixed != "" {
		return []invoiceTarget{{Card: fixed, ExistingMonth: true}}, fixed
	}
	prior := s.CardAliases[src.key()]
	known := map[string]bool{}
	for _, rule := range s.Rules {
		if rule.Card != "" {
			known[rule.Card] = false
		}
	}
	for _, old := range s.Bills {
		if old.Payment[:7] == src.Payment[:7] {
			known[old.Card] = true
		} else if _, ok := known[old.Card]; !ok {
			known[old.Card] = false
		}
	}
	unavailable := map[string]bool{}
	for alias, card := range s.InvoiceCards {
		if !strings.HasPrefix(alias, src.Service+"/") {
			unavailable[card] = true
		}
	}
	choices := []invoiceTarget{}
	for card, current := range known {
		if !unavailable[card] {
			choices = append(choices, invoiceTarget{Card: card, ExistingMonth: current})
		}
	}
	slices.SortFunc(choices, func(a, b invoiceTarget) int {
		if a.ExistingMonth != b.ExistingMonth {
			if a.ExistingMonth {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Card, b.Card)
	})
	name := src.Alias
	for unavailable[name] {
		name = src.Service + "・" + name
	}
	if _, exists := known[name]; !exists && !unavailable[name] {
		choices = append(choices, invoiceTarget{Card: name, New: true})
	}
	if prior != "" {
		return choices, prior
	}
	if len(choices) == 1 || (!unavailable[src.Alias] && slices.ContainsFunc(choices, func(c invoiceTarget) bool { return c.Card == src.Alias && !c.New })) {
		return choices, name
	}
	return choices, ""
}

func (s *ScheduleData) linkInvoice(in ScheduleInput) error {
	src := *in.InvoiceSource
	if (src.Service != "amex" && src.Service != "myjcb") || !invoiceAlias.MatchString(src.Alias) || len(in.Bills) != 1 || len(in.Rules) != 0 {
		return ErrSchedule
	}
	bill := in.Bills[0]
	if _, err := time.Parse(time.DateOnly, src.Payment); err != nil || len(bill.Payment) != 10 || bill.Payment[:7] != src.Payment[:7] || !bill.Confirmed {
		return ErrSchedule
	}
	choices, _ := s.targets(src)
	if !slices.ContainsFunc(choices, func(c invoiceTarget) bool { return c.Card == bill.Card }) {
		return ErrSchedule
	}
	if s.CardAliases == nil {
		s.CardAliases = map[string]string{}
	}
	if s.InvoiceCards == nil {
		s.InvoiceCards = map[string]string{}
	}
	if _, locked := s.InvoiceCards[src.monthKey()]; !locked {
		s.CardAliases[src.key()] = bill.Card
		s.InvoiceCards[src.monthKey()] = bill.Card
	}
	if len(s.InvoiceCards) > 2000 {
		return ErrLimit
	}
	if len(s.CardAliases) > 1000 {
		return ErrLimit
	}
	return nil
}

// 同じカード・引落月に最後に反映したMyJCB明細の件数だけを残す。
func (s *ScheduleData) setPendingPayment(key string, count int) {
	if count == 0 {
		delete(s.PendingPayments, key)
		if len(s.PendingPayments) == 0 {
			s.PendingPayments = nil
		}
		return
	}
	if s.PendingPayments == nil {
		s.PendingPayments = map[string]int{}
	}
	s.PendingPayments[key] = count
}
