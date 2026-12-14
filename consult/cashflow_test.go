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
	if !reflect.DeepEqual(o.MonthEnds, []MonthEnd{{"2032-02-29", 4, -16}}) {
		t.Fatal(o.MonthEnds)
	}
	if o.RequiredFunding.Total != 1 || o.RequiredFunding.Periods[0].Additional != 0 || o.RequiredFunding.Periods[2].Additional != 1 || o.RequiredFunding.DebitRisks[0].Additional != 2 {
		t.Fatal(o.RequiredFunding)
	}
	if !reflect.DeepEqual(o.PlannedFunding.Deadlines, []Deadline{{"2032-02-13", 10, 10}, {"2032-02-15", 6, 16}, {"2032-03-15", 5, 21}}) || o.PlannedFunding.DebitRisks[0].Additional != 22 {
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
