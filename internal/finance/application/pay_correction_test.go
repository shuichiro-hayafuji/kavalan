package application

import (
	"fmt"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestPayCorrectionLimits(t *testing.T) {
	old, n := int64(100), int64(120)
	v := FactIntent{Category: "給与", Date: "2032-03-04", NetIncome: true, Yen: &n}
	var manual, series []domain.Entry
	var lines []domain.BillAllocation
	for i := 0; i < 41; i++ {
		key := fmt.Sprint(i)
		e := domain.Entry{Fact: domain.Fact{Category: v.Category, Date: v.Date, Confidence: "estimated", Yen: &old, ID: key}}
		manual = append(manual, e)
		e.ID = "series/" + key
		series = append(series, e)
		lines = append(lines, domain.BillAllocation{Occurrence: domain.Occurrence{Category: v.Category, Payment: v.Date, Use: "2032-02-29", Key: key, Yen: old}})
	}
	if ids, e := v.EstimatedIncomeIDs(manual); ids != nil || e != ErrCandidate {
		t.Fatal(ids, e)
	}
	if rows, e := v.PayCorrections(series, lines); rows != nil || e != ErrCandidate {
		t.Fatal(rows, e)
	}
	manual[0].Linked = true
	manual[1].Included = true
	if ids, e := v.EstimatedIncomeIDs(manual); e != nil || len(ids) != 39 || ids[0] != "2" {
		t.Fatal(ids, e)
	}
	lines[0].Covered = 10
	lines[1].Review = true
	series[2].Included = true
	series[3].Linked = true
	rows, e := v.PayCorrections(series, lines)
	if e != nil || len(rows) != 37 || rows[0].Key != "4" || rows[0].Before != old || rows[0].Amount != n || rows[0].Use != "2032-02-29" || *series[4].Yen != 100 {
		t.Fatal(rows, e)
	}
}
