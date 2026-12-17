package consult

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCashflowReconcile(t *testing.T) {
	s := fixture()
	s.AsOf = "2032-02-13T13:30:00+09:00"
	s.BalanceSource = "fixture"
	s.Evidence = map[string]Evidence{"a": {Source: "bank", Included: true}}
	s.Facts = append(s.Facts, Fact{"x", "cash", "2032-02-16", yen(-90), "estimated"}, Fact{"y", "bonus", "2032-02-16", yen(100), "confirmed"})
	data, err := s.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	cmp, err := s.Compare(nil)
	if err != nil || !reflect.DeepEqual(data.Planned, cmp.Current.Forecast) || !reflect.DeepEqual(data.Required, cmp.Required) {
		t.Fatal(data, err)
	}
	if data.Planned.Days[3].DebitFirstGap != 45 || data.Entries[0].Reason != "基準残高に反映済み" {
		t.Fatal(data)
	}
	for _, row := range []struct {
		budget bool
	}{{true}, {false}} {
		report := data.Required
		if row.budget {
			report = data.Planned
		}
		n := s.Opening
		for _, d := range report.Days {
			for _, e := range data.Entries {
				if e.Date == d.Date && e.Reason == "" && (!e.Budget || row.budget) {
					n += *e.Yen
				}
			}
			if n != d.Closing {
				t.Fatal(d, n)
			}
		}
	}
}
func TestCashflowAccess(t *testing.T) {
	b := testBook(t)
	for _, tc := range []struct {
		access       bool
		method, path string
		code         int
	}{
		{false, "GET", "/v1/forecast-window", 401}, {true, "GET", "/v1/forecast-window", 200}, {true, "POST", "/v1/forecast-window", 405}, {true, "GET", "/v1/forecast-window?user=other", 400},
		{false, "GET", "/v1/purchases", 401}, {true, "GET", "/v1/purchases", 200}, {true, "POST", "/v1/purchases", 405}, {true, "GET", "/v1/purchases?user=other", 400},
		{false, "GET", "/v1/schedule", 401}, {true, "GET", "/v1/schedule", 200}, {true, "POST", "/v1/schedule", 405}, {true, "GET", "/v1/schedule?user=other", 400},
		{false, "GET", "/v1/cashflow", 401}, {true, "GET", "/v1/cashflow", 200}, {true, "POST", "/v1/cashflow", 405}, {true, "GET", "/v1/cashflow?user=other", 400},
	} {
		h := App(func(_ *http.Request, write bool) (*Book, error) {
			if !tc.access || write {
				return nil, ErrUnauthorized
			}
			return b, nil
		}, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.code || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w)
		}
	}
}

func TestCashflowDeadlinesAndMonthEnds(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts, Fact{"unknown", "未定", "", yen(120), "unknown"}, Fact{"extra", "未確認", "2032-02-15", nil, "unknown"}, Fact{"withdraw", "引落", "2032-02-15", yen(-12), "confirmed"})
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(o.MonthEnds, []MonthEnd{{Date: "2032-02-29", Required: 4, Planned: -16}}) {
		t.Fatal(o.MonthEnds)
	}
	if o.RequiredFunding.Total != 1 || o.RequiredFunding.Periods[0].Additional != 0 || o.RequiredFunding.Periods[2].Additional != 1 || o.RequiredFunding.DebitRisks[0].Additional != 2 {
		t.Fatal(o.RequiredFunding)
	}
	if !reflect.DeepEqual(o.PlannedFunding.Deadlines, []Deadline{{Date: "2032-02-13", Additional: 10, Cumulative: 10}, {Date: "2032-02-15", Additional: 6, Cumulative: 16}, {Date: "2032-03-15", Additional: 5, Cumulative: 21}}) || o.PlannedFunding.DebitRisks[0].Additional != 22 {
		t.Fatal(o.PlannedFunding)
	}
	if o.Entries[2].Reason != "日付未確認" || o.Entries[3].Reason != "金額未確認" {
		t.Fatal(o.Entries)
	}
	preview, e := s.Funding(FundingRequest{Version: s.Version})
	if e != nil || !reflect.DeepEqual(preview.Current, o.PlannedFunding) {
		t.Fatal(e)
	}
}

func TestPaydayAndAnchorAreIndependent(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Opening: 12, Start: "2032-02-10", End: "2032-03-10",
		Facts: []Fact{
			{"first", "給与", "2032-02-10", yen(1), "confirmed"},
			{"pay1", "給与", "2032-02-13", yen(10), "estimated"},
			{"pay2", "給与", "2032-02-13", yen(10), "confirmed"},
			{"due", "引落", "2032-02-13", yen(-15), "confirmed"},
			{"unknown", "給与", "2032-02-15", yen(500), "unknown"},
			{"negative", "給与", "2032-02-16", yen(-1), "confirmed"},
			{"later", "給与", "2032-03-03", yen(10), "confirmed"},
			{"bonus", "賞与", "2032-03-04", yen(3), "estimated"},
			{"missing", "給与", "", yen(10), "unknown"},
			{"outside", "給与", "2032-03-11", yen(10), "confirmed"}},
		Budgets: []Budget{{ID: "b", Category: "生活費", Start: "2032-02-10", End: "2032-02-14", Mode: "dated", Payment: "2032-02-13", Limit: 5}}}
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(o.BeforePaydays, []BeforePayday{
		{MonthEnd: MonthEnd{Date: "2032-02-12", Required: 13, Planned: 13}, Payday: "2032-02-13", Confidence: "estimated", RequiredRisk: 2, PlannedRisk: 7},
		{MonthEnd: MonthEnd{Date: "2032-03-02", Required: 17, Planned: 12}, Payday: "2032-03-03", Confidence: "confirmed", RequiredRisk: 0, PlannedRisk: 0},
	}) || !reflect.DeepEqual(o.PeriodEnds, []MonthEnd{{Date: "2032-02-14", Required: 18, Planned: 13}}) || !reflect.DeepEqual(o.MonthEnds, []MonthEnd{{Date: "2032-02-29", Required: 17, Planned: 12}}) {
		t.Fatal(o.BeforePaydays, o.MonthEnds, o.PeriodEnds)
	}
	s.Anchor = 1
	o, e = s.Cashflow()
	if e != nil || !reflect.DeepEqual(o.PeriodEnds, o.MonthEnds) {
		t.Fatal(o.PeriodEnds, e)
	}
}

func TestDailyImpactAcrossPeriods(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"food", "食費", s.Start, "2032-02-15", 11, 1, "daily", ""})
	s.Facts = append(s.Facts, Fact{"due", "必須支出", "2032-02-15", yen(-14), "confirmed"}, Fact{"unchecked", "見込外", "2032-02-15", yen(-100), "unknown"})
	data, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	if len(data.Impact) != len(data.Planned.Days) {
		t.Fatal("missing days")
	}
	first := data.Impact[s.Start]
	if first.PlannedOpening != 10 || first.Allocation != -24 || first.BeforeAllocation != 10 || first.PlannedPrior != 0 {
		t.Fatal(first)
	}
	if data.Impact["2032-02-14"].Allocation != -3 || data.Impact["2032-02-14"].PlannedPrior != 14 {
		t.Fatal("daily remainder or prior")
	}
	next := data.Impact["2032-02-15"]
	if next.PlannedOpening != -17 || next.RequiredOpening != 10 || next.PlannedPrior != 17 || next.RequiredPrior != 0 || next.Income != 6 || next.Expense != -14 || next.BeforeAllocation != -25 || next.Allocation != -3 {
		t.Fatal(next)
	}
	// 入金前の不足には、前日分・当日の必須支出・当日の食費をすべて含める。
	if d := data.Planned.Days[2]; d.Closing != -28 || d.Additional != 11 || d.DebitFirstGap != 17+14+3 {
		t.Fatal(d)
	}
	if data.Required.Days[2].Additional != 0 || data.Required.Days[2].DebitFirstGap != 4 {
		t.Fatal("intraday risk became deadline")
	}
	var modes []string
	for _, row := range data.Entries {
		if row.Date == s.Start && row.Budget {
			modes = append(modes, row.Mode)
		}
	}
	if !reflect.DeepEqual(modes, []string{"dated", "daily"}) {
		t.Fatal(modes)
	}
	var prior, required int64
	for i, p := range data.Planned.Days {
		r := data.Required.Days[i]
		d := data.Impact[p.Date]
		if d.RequiredOpening+d.Expense+d.Income != r.Closing || d.PlannedOpening+d.Expense+d.Income != d.BeforeAllocation || d.BeforeAllocation+d.Allocation != p.Closing {
			t.Fatal("balance", p.Date, d)
		}
		if d.PlannedPrior != prior || d.RequiredPrior != required || p.Additional != max(0, -p.Closing-prior) || r.Additional != max(0, -r.Closing-required) {
			t.Fatal("funding", p.Date, d)
		}
		required += r.Additional
		prior += p.Additional
	}
	if required != data.RequiredFunding.Total || prior != data.PlannedFunding.Total {
		t.Fatal("funding totals")
	}
}

func TestDailyImpactAfterRebase(t *testing.T) {
	s := evidenceFixture(t)
	s.ForecastStart = "2032-02-14"
	s.AsOf = "2032-02-14T10:00:00+09:00"
	s.Budgets = []Budget{{"food", "食費", s.Start, s.End, 11, 1, "daily", ""}, {"home", "日用品", s.Start, s.End, 5, 2, "dated", s.Start}, {"u", "未定", s.Start, s.End, 7, 0, "unknown", ""}}
	data, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	if len(data.Impact) != 3 || data.Impact[s.ForecastStart].Allocation != -7 || data.Impact[s.ForecastStart].Income != 0 || data.Impact[s.ForecastStart].PlannedOpening != 100 || data.Impact["2032-02-15"].Income != 321 {
		t.Fatal(data.Impact)
	}
	if _, ok := data.Impact[s.Start]; ok {
		t.Fatal("included history")
	}
}

func TestCashflowBeforeFirstBudget(t *testing.T) {
	s := Snapshot{Start: "2032-03-15", ForecastStart: "2032-03-20", End: "2032-04-14", Version: "v", AsOf: "2032-03-20T10:00:00+09:00", BalanceSource: "テスト", Opening: 1100, Anchor: 15}
	o, err := s.Cashflow()
	if err != nil || o.Budgets == nil || len(o.Budgets) != 0 || len(o.Planned.Periods) != 1 || o.Planned.Periods[0].Start != s.ForecastStart || o.Planned.Periods[0].End != s.End {
		t.Fatal(err, o.Budgets, o.Planned.Periods)
	}
}

func TestIndependentCashAlerts(t *testing.T) {
	s := fixture()
	s.Budgets = nil
	s.Facts = []Fact{
		{"early", "固定費", "2032-02-14", yen(-125), "confirmed"},
		{"early-in", "入金", "2032-02-14", yen(35), "confirmed"},
		{"later", "引落", "2032-02-16", yen(-30), "confirmed"},
		{"undated", "未定", "", yen(100), "unknown"},
	}
	check := func() Overview {
		t.Helper()
		v, err := s.Cashflow()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := check()
	for _, a := range []CashAlerts{v.RequiredAlerts, v.PlannedAlerts} {
		if a.FirstDebit == nil || a.FirstDebit.Date != "2032-02-14" || a.FirstDebit.DebitFirstGap != 25 || a.FirstClosing == nil || a.FirstClosing.Date != "2032-02-16" || a.FirstClosing.Closing != -20 {
			t.Fatal(a)
		}
	}
	if v.PlannedFunding.Total != 20 || len(v.PlannedFunding.Deadlines) != 1 || v.PlannedFunding.Deadlines[0].Date != "2032-02-16" {
		t.Fatal(v.PlannedFunding)
	}
	s.Budgets = []Budget{{ID: "f", Category: "食費", Start: s.Start, End: s.End, Limit: 12, Mode: "dated", Payment: "2032-02-14"}}
	v = check()
	a := v.PlannedAlerts
	if a.FirstClosing == nil || a.FirstDebit == nil || a.FirstClosing.Date != a.FirstDebit.Date || a.FirstClosing.Closing != -2 || a.FirstDebit.DebitFirstGap != 37 || v.PlannedFunding.Total != 32 || v.RequiredFunding.Total != 20 || len(v.PlannedFunding.Deadlines) != 2 {
		t.Fatal(v.PlannedFunding)
	}
	s.Budgets = nil
	s.Facts = s.Facts[:2]
	v = check()
	if v.PlannedAlerts.FirstClosing != nil || v.PlannedAlerts.FirstDebit == nil || v.PlannedFunding.Total != 0 {
		t.Fatal(v.PlannedAlerts)
	}
	s.Facts = nil
	v = check()
	if v.PlannedAlerts != (CashAlerts{}) || v.RequiredAlerts != (CashAlerts{}) {
		t.Fatal("stale warnings")
	}
}

func TestCashflowCorrectionTargets(t *testing.T) {
	s := adjustmentFixture()
	s.Schedule.Rules = append(s.Schedule.Rules, Series{ID: "other", Category: "交通費", First: "2031-12-10", Last: "2031-12-10", Every: 1, Yen: -250})
	plan, e := BuildSchedule(s.Start, s.End, s.Schedule.Rules, nil)
	if e != nil {
		t.Fatal(e)
	}
	s.Evidence = map[string]Evidence{}
	for _, row := range plan.Rows {
		s.Facts = append(s.Facts, row.Fact)
		s.Evidence[row.Fact.ID] = row.Evidence
	}
	s.Facts = append(s.Facts, Fact{"manual", "交通費", "2031-12-10", yen(-250), "estimated"})
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	var keys []string
	for _, row := range o.Entries {
		if row.Date == "2031-12-10" {
			keys = append(keys, row.CorrectionKey)
		}
		if row.Date > s.End && row.CorrectionKey != "" {
			t.Fatal(row)
		}
	}
	if !reflect.DeepEqual(keys, []string{"pass/2031-11", "other/2031-12", ""}) {
		t.Fatal(keys)
	}
	for index, modify := range []func(*Snapshot){
		func(s *Snapshot) { s.linked = map[string]string{s.Facts[0].ID: "bank"} },
		func(s *Snapshot) {
			s.ForecastStart = "2031-12-10"
			s.AsOf = "2031-12-10T15:00:00+09:00"
			s.BalanceSource = "fixture"
			s.Facts[0].Confidence = "confirmed"
			s.Evidence[s.Facts[0].ID] = Evidence{Included: true}
		},
		func(s *Snapshot) { s.Facts[0].Yen = yen(-123) },
		func(s *Snapshot) { s.Facts[0].Confidence = "confirmed" },
		func(s *Snapshot) { s.Schedule.Bills = []Bill{{Card: "A", Payment: "2031-12-10", Amount: 100}} },
		func(s *Snapshot) {
			s.Schedule.Bills = []Bill{{Card: "A", Payment: "2031-12-10", Amount: 100, Included: map[string]int64{"pass/2031-11": 100}}}
			s.Facts[0].Yen = yen(-150)
		},
	} {
		copy := clone(s)
		modify(&copy)
		o, e := copy.Cashflow()
		if e != nil {
			t.Fatal(index, e)
		}
		if o.Entries[0].CorrectionKey != "" {
			t.Fatal(o.Entries[0])
		}
	}
}

func TestCashflowCorrectionAfterReschedule(t *testing.T) {
	s := adjustmentFixture()
	rules := s.Schedule.Rules
	s.Schedule = ScheduleData{}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	review, err := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: rules})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{review.ID, s.Version, "setup"}); err != nil {
		t.Fatal(err)
	}
	snapshot := b.Snapshot()
	old, err := snapshot.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	key := old.Entries[0].CorrectionKey
	if key != "pass/2031-11" {
		t.Fatal(key)
	}
	req := ScheduleInput{Version: old.Version, Single: &SinglePayment{Key: key, Payment: "2032-01-17", Amount: 310}}
	review, err = b.ReviewSchedule(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{review.ID, old.Version, "move"}); err != nil {
		t.Fatal(err)
	}
	updated, err := b.Snapshot().Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range updated.Entries {
		if entry.CorrectionKey == key {
			count++
			if entry.Date != "2032-01-17" || *entry.Yen != -310 {
				t.Fatal(entry)
			}
		}
	}
	if updated.Version == old.Version || count != 1 || !reflect.DeepEqual(review.After.Forecast, updated.Planned) {
		t.Fatal("cashflow differs from review")
	}
	if _, err := b.ReviewSchedule(req); err != ErrStale {
		t.Fatal(err)
	}
}

func splitInvoiceFixture(t *testing.T) Snapshot {
	t.Helper()
	s := fixture()
	s.Start = "2032-02-01"
	s.End = "2032-03-31"
	s.Facts = nil
	s.Budgets = s.Budgets[:1]
	s.Schedule.Rules = []Series{cardSeries("split"), cardSeries("review"), cardSeries("extra")}
	s.Schedule.Bills = []Bill{
		{Card: "A", Payment: "2032-02-15", Amount: 40, Included: map[string]int64{"split/2032-02": 5, "extra/2032-02": 0}},
		{Card: "A", Payment: "2032-03-15", Amount: 10, Included: map[string]int64{"split/2032-02": 10}},
	}
	plan, err := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range plan.Rows {
		s.Facts = append(s.Facts, r.Fact)
	}
	s.Purchases = []Purchase{{ID: "p", BudgetID: "f", Use: "2032-02-12", Method: "card", PaymentID: s.Facts[0].ID, Label: "lunch", Amount: 4}}
	s.linked = map[string]string{s.Facts[0].ID: "bank"}
	s.Facts = append(s.Facts, Fact{"bank", "debit", "2032-02-15", yen(-40), "confirmed"})
	return s
}

func TestCashInvoiceSplit(t *testing.T) {
	s := splitInvoiceFixture(t)
	o, err := s.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	a, b := o.Entries[len(s.Facts)-1].Invoice, o.Entries[1].Invoice
	if o.Entries[0].Invoice != nil || a == nil || b == nil || a.Unassigned != 31 || b.Unassigned != 0 || len(a.Items) != 4 || len(b.Items) != 1 {
		t.Fatal(a, b)
	}
	if x := a.Items[0]; x.Included != 5 || x.OtherBills != 10 || x.Remaining != 5 || x.Reason != "" || b.Items[0].OtherBills != 5 {
		t.Fatal(x)
	}
	if a.Items[1].Reason == "" || a.Items[2].Reason != "" || a.Items[2].Remaining != 20 || a.Items[3].Included != 4 {
		t.Fatal(a)
	}
	if got := o.Required.Days[len(o.Required.Days)-1].Closing; got != 25 {
		t.Fatal(got)
	}
}
