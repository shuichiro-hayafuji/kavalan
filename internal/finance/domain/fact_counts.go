package domain

// FactCounts は一つの照会範囲での確認状況。日付や金額の欠落は未確認の内数。
type FactCounts struct {
	Confirmed, Estimated, Unknown int
	Undated, MissingAmount        int
}

func (c *FactCounts) Observe(f Fact) {
	if f.Date == "" {
		c.Undated++
	}
	if f.Yen == nil {
		c.MissingAmount++
	}
	switch {
	case f.Date == "" || f.Yen == nil:
		c.Unknown++
	case f.Confidence == "confirmed":
		c.Confirmed++
	case f.Confidence == "estimated":
		c.Estimated++
	default:
		c.Unknown++
	}
}

func (c FactCounts) Empty() bool        { return c.Confirmed+c.Estimated+c.Unknown == 0 }
func (c FactCounts) AllConfirmed() bool { return !c.Empty() && c.Unknown == 0 && c.Estimated == 0 }
