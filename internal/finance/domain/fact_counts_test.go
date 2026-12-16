package domain

import "testing"

func TestFactCounts(t *testing.T) {
	var c FactCounts
	if !c.Empty() || c.AllConfirmed() {
		t.Fatal(c)
	}
	n := int64(1)
	f := Fact{Date: "2032-02-29", Yen: &n, Confidence: "confirmed"}
	c.Observe(f)
	if !c.AllConfirmed() || c.Empty() {
		t.Fatal(c)
	}
	f.Confidence = "estimated"
	c.Observe(f)
	if c.AllConfirmed() {
		t.Fatal(c)
	}
	f.Confidence = "unknown"
	c.Observe(f)
	c.Observe(Fact{Confidence: "confirmed"})
	c.Observe(Fact{Confidence: "estimated", Yen: &n})
	c.Observe(Fact{Confidence: "confirmed", Date: f.Date})
	if c != (FactCounts{Confirmed: 1, Estimated: 1, Unknown: 4, Undated: 2, MissingAmount: 2}) {
		t.Fatal(c)
	}
}
