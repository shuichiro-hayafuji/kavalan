package consult

import (
	"math/big"
	"testing"
)

func checkPeriodBalances(t *testing.T, s Snapshot) Overview {
	t.Helper()
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	if len(o.PeriodBalances) != len(o.Planned.Periods) {
		t.Fatal(o.PeriodBalances)
	}
	for _, planned := range []bool{false, true} {
		report := o.Required
		if planned {
			report = o.Planned
		}
		running := big.NewInt(s.Opening)
		day := 0
		for _, p := range report.Periods {
			b := o.PeriodBalances[p.Start]
			opening, closing, allocation := b.RequiredOpening, b.RequiredClosing, "0"
			if planned {
				opening, closing, allocation = b.PlannedOpening, b.PlannedClosing, b.Allocation
			}
			if b.End != p.End || running.String() != opening {
				t.Fatal(p, b, running)
			}
			for _, value := range []string{b.Income, b.Expense, allocation} {
				n, ok := new(big.Int).SetString(value, 10)
				if !ok {
					t.Fatal(value)
				}
				running.Add(running, n)
			}
			for report.Days[day].Date < p.End {
				day++
			}
			if running.String() != closing || running.Cmp(big.NewInt(report.Days[day].Closing)) != 0 {
				t.Fatal(planned, p, b, running)
			}
		}
	}
	return o
}

func TestPeriodBalances(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"food", "食費", s.Start, "2032-02-15", 11, 1, "daily", ""}, Budget{"free", "自由費", "2032-03-15", s.End, 15, 2, "hold", ""}, Budget{"pending", "未配分", s.Start, s.End, 20, 0, "unknown", ""})
	s.Facts = append(s.Facts, Fact{ID: "due", Category: "必須支出", Date: "2032-02-15", Yen: yen(-14), Confidence: "estimated"}, Fact{ID: "pending", Category: "確認待ち", Date: s.Start, Yen: yen(200), Confidence: "unknown"}, Fact{ID: "extra", Category: "確定入金", Date: "2032-03-14", Yen: yen(11), Confidence: "confirmed"})
	o := checkPeriodBalances(t, s)
	a, b, c := o.PeriodBalances[s.Start], o.PeriodBalances["2032-02-15"], o.PeriodBalances["2032-03-15"]
	if a.Income != "0" || a.Allocation != "-27" || a.PlannedClosing != "-17" || a.RequiredClosing != "10" ||
		b.Income != "17" || b.EstimatedIncome != "6" || b.Expense != "-14" || b.EstimatedExpense != "-14" || b.Allocation != "-3" ||
		c.Expense != "-5" || c.EstimatedExpense != "0" || c.Allocation != "-13" {
		t.Fatal(a, b, c)
	}
	checkPeriodBalances(t, mealBillFixture(t))
	s = evidenceFixture(t)
	s.ForecastStart = "2032-02-14"
	s.AsOf = "2032-02-14T10:00:00+09:00"
	o = checkPeriodBalances(t, s)
	if o.PeriodBalances[s.ForecastStart].Income != "0" || o.PeriodBalances["2032-02-15"].Income != "321" {
		t.Fatal(o.PeriodBalances)
	}
}

func TestPeriodBalanceLargeTotals(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-04-17", Anchor: 15}
	for _, d := range []string{s.Start, s.End} {
		s.Facts = append(s.Facts, Fact{ID: "in" + d, Category: "入金", Date: d, Yen: yen(5000000000000000000), Confidence: "confirmed"}, Fact{ID: "out" + d, Category: "出金", Date: d, Yen: yen(-5000000000000000000), Confidence: "confirmed"})
	}
	b := checkPeriodBalances(t, s).PeriodBalances[s.Start]
	if b.Income != "10000000000000000000" || b.Expense != "-10000000000000000000" {
		t.Fatal(b)
	}
}

func TestPeriodSources(t *testing.T) {
	s := fundingFixture()
	s.Budgets = []Budget{{"one", "共通", s.Start, "2032-02-15", 11, 1, "daily", ""}}
	s.Facts = []Fact{
		{ID: "later", Category: "共通", Date: "2032-02-14", Yen: yen(-2), Confidence: "estimated"},
		{ID: "early", Category: "共通", Date: s.Start, Yen: yen(-3), Confidence: "confirmed"},
		{ID: "refund", Category: "共通", Date: s.Start, Yen: yen(2), Confidence: "confirmed"},
		{ID: "excluded", Category: "共通", Date: s.Start, Yen: yen(-10), Confidence: "unknown"},
	}
	o := checkPeriodBalances(t, s)
	a := o.PeriodBalances[s.Start].Sources
	if len(a) != 3 || a[0].Kind != "income" || a[0].Total != "2" || a[1].Kind != "expense" || a[1].Total != "-5" || a[2].Kind != "budget" || a[2].Total != "-7" {
		t.Fatal(a)
	}
	if len(a[1].Lines) != 2 || a[1].Lines[0].Date != s.Start || a[1].Lines[1].Confidence != "estimated" || a[2].Lines[0].Mode != "daily" || a[2].Lines[0].Yen != "-4" {
		t.Fatal(a)
	}
	b := o.PeriodBalances["2032-02-15"].Sources
	if len(b) != 1 || b[0].Total != "-3" || len(b[0].Lines) != 1 || b[0].Lines[0].Date != "2032-02-15" || len(o.PeriodBalances["2032-03-15"].Sources) != 0 {
		t.Fatal(b)
	}
}
