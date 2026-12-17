package application

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

	"testing"
)

func TestFactDisclosure(t *testing.T) {
	const day = "2032-02-15"
	n := int64(1)
	entries := []domain.Entry{
		{Fact: domain.Fact{ID: "scheduled", Category: "A", Date: day, Yen: &n, Confidence: "estimated"}, Linked: true},
		{Fact: domain.Fact{ID: "private", Category: "B", Date: day, Yen: &n, Confidence: "confirmed"}, Included: true},
		{Fact: domain.Fact{ID: "waiting", Category: "A", Confidence: "unknown"}},
	}
	links := map[string]string{"scheduled": "private"}
	a := SelectFacts(entries, links, day, day, day, "A")
	if len(a.Facts) != 2 || len(a.Excluded) != 2 || a.Excluded["scheduled"] != "CSVの入出金と照合済み" || a.Excluded["waiting"] != "確認待ち" || len(a.Links) != 1 || a.Links[0] != (FactLink{Scheduled: "scheduled"}) {
		t.Fatal(a)
	}
	b := SelectFacts(entries, links, day, day, day, "B")
	if len(b.Facts) != 1 || len(b.Excluded) != 1 || b.Excluded["private"] != "基準残高に反映済み" || len(b.Links) != 1 || b.Links[0] != (FactLink{CSV: "private"}) {
		t.Fatal(b)
	}
}
