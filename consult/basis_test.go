package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestBasisRollAndHistory(t *testing.T) {
	s := Snapshot{Start: "2032-03-15", End: "2032-05-14", Version: "v", Anchor: 15, Opening: 100, AsOf: "2032-03-15T00:00:00+09:00", BalanceSource: "初期",
		Facts:     []Fact{{ID: "old", Category: "現金", Date: "2032-03-16", Yen: yen(-6), Confidence: "confirmed"}, {ID: "expected", Category: "給与", Date: "2032-04-15", Yen: yen(30), Confidence: "estimated"}, {ID: "paid", Category: "通信", Date: "2032-04-16", Yen: yen(-5), Confidence: "confirmed"}, {ID: "due", Category: "会費", Date: "2032-04-16", Yen: yen(-4), Confidence: "confirmed"}, {ID: "new", Category: "追加", Date: "2032-04-16", Yen: yen(2), Confidence: "estimated"}},
		Budgets:   []Budget{{"old", "食費", "2032-03-15", "2032-04-14", 15, 6, "daily", ""}, {"current", "食費", "2032-04-15", "2032-05-14", 29, 0, "daily", ""}, {"home", "日用品", "2032-04-15", "2032-05-14", 9, 0, "dated", "2032-04-15"}},
		Purchases: []Purchase{{"a", "old", "2032-03-16", "debit", "old", "昼食", 6}}}
	backup := privateDir(t)
	b, e := OpenLocalBook(privateDir(t), backup, s)
	if e != nil {
		t.Fatal(e)
	}
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/basis", nil))
	var data BalanceView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Items) != 5 {
		t.Fatal(w.Code)
	}
	in := Rebase{"v", Balance{"2032-04-15T16:00:00Z", yen(119), "銀行"}, map[string]string{"paid": "included", "due": "pending"}}
	raw, _ := json.Marshal(in)
	w = request(h, "facts/basis", string(raw))
	var r RebaseReview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.ID == "" || len(r.Items) != 3 || len(r.PastPending) != 1 ||
		len(r.PastConfirmed) != 1 || r.PastConfirmed[0].ID != "old" || r.BeforeBalance.AsOf != s.AsOf || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("preview", w.Code)
	}
	if r.After.Forecast.Days[0].Closing != 107 || r.After.Forecast.Days[28].Closing != 79 {
		t.Fatal(r.After.Forecast.Days[0], r.After.Forecast.Days[28])
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "save"}); e != nil {
		t.Fatal(e)
	}
	recovered := openTest(t, privateDir(t), backup)
	current := recovered.Snapshot()
	o, e := current.Cashflow()
	if e != nil || o.Required.Days[0].Date != "2032-04-16" || o.Required.Days[0].Closing != 117 || o.Required.Excluded["fact/paid"] != "基準残高に反映済み" || o.Required.Excluded["fact/old"] != "期間外" {
		t.Fatal("basis", e)
	}
	l, e := current.Ledger()
	if e != nil || len(l.Periods) != 2 || l.Periods[0].Purchases != 6 || l.Periods[1].Purchases != 0 {
		t.Fatal(e)
	}
	if _, e = recovered.ReviewBasis(in); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	in.Version = current.Version
	if r, e := recovered.ReviewBasis(in); e != nil || r.ID != "" {
		t.Fatal("repeat", e)
	}
	in.Status["paid"] = "pending"
	if r, e := recovered.ReviewBasis(in); e != nil || r.ID == "" || r.After.Forecast.Days[0].Closing != 102 {
		t.Fatal("pending", e)
	}
}

func TestBasisRequiresExplicitStatus(t *testing.T) {
	b := testBook(t)
	for _, v := range []map[string]string{nil, {"a": "yes"}, {"a": "included", "b": "pending"}, {"a": "pending", "c": "included"}} {
		if _, e := b.ReviewBasis(Rebase{"v1", Balance{"2032-02-13T17:00:00+09:00", yen(10), "銀行"}, v}); !errors.Is(e, ErrCandidate) {
			t.Fatal(e, v)
		}
	}
	for _, d := range []string{"2032-02-12", "2032-02-17", "invalid"} {
		if _, e := b.ReviewBasis(Rebase{"v1", Balance{d + "T00:00:00+09:00", yen(10), "銀行"}, nil}); !errors.Is(e, ErrCandidate) {
			t.Fatal(e)
		}
	}
}
func TestBasisPreservesManagedBill(t *testing.T) {
	b := spendingBook(t)
	bill := Bill{Card: "X", Payment: "2032-02-15", Amount: 9, Confirmed: true}
	r, e := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{bill}})
	if e != nil {
		t.Fatal(e)
	}
	v, e := b.Import(ConfirmImport{r.ID, r.Version, "a"})
	if e != nil {
		t.Fatal(e)
	}
	br, e := b.ReviewBasis(Rebase{v.Version, Balance{"2032-02-15T13:00:00+09:00", yen(40), "銀行"}, map[string]string{"bill/X/2032-02": "included"}})
	if e != nil {
		t.Fatal(e)
	}
	v, e = b.Import(ConfirmImport{br.ID, br.Version, "b"})
	if e != nil {
		t.Fatal(e)
	}
	r, e = b.ReviewSchedule(ScheduleInput{Version: v.Version, Bills: []Bill{{Card: "Y", Payment: "2032-02-16", Amount: 8}}})
	if e != nil || r.After.Forecast.Excluded["fact/bill/X/2032-02"] != "基準残高に反映済み" {
		t.Fatal(e)
	}
}

func TestBasisSurvivesOverlappingCSV(t *testing.T) {
	b := testBook(t)
	rows, e := b.Snapshot().ParseCSV(CSVInput{"v1", header + bank})
	if e != nil {
		t.Fatal(e)
	}
	c := rows.Rows[0].Candidate
	c.Select = true
	r, e := b.ReviewFacts(Intake{Version: "v1", Rows: []Candidate{c}})
	if e != nil {
		t.Fatal(e)
	}
	saved, e := b.Import(ConfirmImport{r.ID, r.Version, "bank"})
	if e != nil {
		t.Fatal(e)
	}
	br, e := b.ReviewBasis(Rebase{saved.Version, Balance{"2032-02-15T12:00:00+09:00", yen(50), "口座"}, map[string]string{c.Fact.ID: "included"}})
	if e != nil {
		t.Fatal(e)
	}
	saved, e = b.Import(ConfirmImport{br.ID, br.Version, "balance"})
	if e != nil {
		t.Fatal(e)
	}
	again, e := b.Snapshot().ParseCSV(CSVInput{saved.Version, header + bank})
	if e != nil || again.Rows[0].Status != "registered" || !again.Rows[0].Candidate.Evidence.Included {
		t.Fatal("重複取込", e)
	}
	r, e = b.ReviewFacts(Intake{Version: saved.Version, Rows: []Candidate{c}})
	if e != nil || r.ID != "" {
		t.Fatal("再計上", e)
	}
}

func TestBasisLinkedCSV(t *testing.T) {
	b := spendingBook(t)
	bill := Bill{Card: "A", Payment: "2032-02-15", Confirmed: true, Amount: 7}
	r, e := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{bill}})
	if e != nil {
		t.Fatal(e)
	}
	v, e := b.Import(ConfirmImport{r.ID, r.Version, "new"})
	if e != nil {
		t.Fatal(e)
	}
	br, e := b.ReviewBasis(Rebase{v.Version, Balance{"2032-02-15T12:00:00+09:00", yen(100), "残高"}, map[string]string{"bill/A/2032-02": "included"}})
	if e != nil {
		t.Fatal(e)
	}
	v, e = b.Import(ConfirmImport{br.ID, br.Version, "balance"})
	if e != nil {
		t.Fatal(e)
	}
	c := Candidate{Fact: Fact{ID: "csv/test", Category: "銀行", Date: "2032-02-15", Yen: yen(-7), Confidence: "confirmed"}, Evidence: Evidence{Source: "明細"}, Select: true}
	rr, e := b.ReviewFacts(Intake{Version: v.Version, Rows: []Candidate{c}, Decisions: []Decision{{CSV: "csv/test", Scheduled: "bill/A/2032-02", Choice: "same"}}})
	if e != nil || !reflect.DeepEqual(rr.Before.Forecast.Days, rr.After.Forecast.Days) {
		t.Fatal("二重計上", e)
	}
}

func TestRebaseFundingOnlyCoversRemainingDates(t *testing.T) {
	s := fundingFixture()
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	review, err := b.ReviewBasis(Rebase{Version: s.Version, Balance: Balance{AsOf: "2032-02-16T10:00:00+09:00", Yen: yen(3), Source: "テスト"}})
	if err != nil || review.ID == "" {
		t.Fatal(err)
	}
	if *review.Before.Funding != (FundingSummary{Coverage{10, s.Start}, 1}) || *review.After.Funding != (FundingSummary{Coverage{2, "2032-03-15"}, 0}) {
		t.Fatal(review.Before.Funding, review.After.Funding)
	}
	if review.After.Forecast.Days[0].Date != "2032-02-16" || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("基準日更新の試算")
	}
}

func TestForecastWindowMatchesRebasedImport(t *testing.T) {
	s := fixture()
	s.Start = "2031-12-15"
	s.End = "2032-02-29"
	s.ForecastStart = "2032-02-13"
	s.AsOf = "2032-02-13T08:00:00+09:00"
	s.BalanceSource = "テスト"
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	for _, path := range []string{"/v1/forecast-window", "/v1/schedule"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		var window ForecastWindow
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &window) != nil || window != (ForecastWindow{Version: "v1", Start: "2032-02-13", End: "2032-02-29"}) {
			t.Fatal(path, w.Code, window)
		}
		if path == "/v1/forecast-window" {
			var fields map[string]interface{}
			if json.Unmarshal(w.Body.Bytes(), &fields) != nil || len(fields) != 3 {
				t.Fatal("期間取得に不要な項目")
			}
		}
	}
	staged := stageTest(t, b, -8, "short")
	result, err := b.Import(staged)
	if err != nil {
		t.Fatal(err)
	}
	periods := result.Current.Forecast.Periods
	if result.Current.Funding == nil || periods[0].Start != s.ForecastStart || periods[len(periods)-1].End != s.End || result.Current.Funding.Total != 23 {
		t.Fatal(result.Current.Funding, periods)
	}
	if _, err = b.Snapshot().ParseCSV(CSVInput{Version: s.Version}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}

func TestFirstStatementBasisChoice(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-04-20", Anchor: 15, Opening: 200, AsOf: "2032-04-14T23:00:00Z", BalanceSource: "見本"}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	csv := header + "bank,alpha,one,2032-04-15,80,見本入金,confirmed,false\nbank,alpha,two,2032-04-15,-15,見本出金,confirmed,true\n"
	parse := func() *CSVReview {
		snap := b.Snapshot()
		rows, err := snap.ParseCSV(CSVInput{snap.Version, csv})
		if err != nil || rows.AsOf != snap.AsOf || rows.BasisDate != snap.since() {
			t.Fatal(err)
		}
		return &rows
	}
	batch := parse()
	in := Intake{Version: batch.Version}
	for _, row := range batch.Rows {
		c := row.Candidate
		c.Select = true
		in.Rows = append(in.Rows, c)
	}
	for _, choice := range []string{"", "not_chosen", "included"} {
		in.Rows[0].BasisChoice = choice
		if _, err = b.ReviewFacts(in); !errors.Is(err, ErrCandidate) {
			t.Fatal("missing choice", err)
		}
	}
	in.Rows[1].BasisChoice = "pending"
	r, err := b.ReviewFacts(in)
	if err != nil || r.ID == "" || !r.Rows[0].Candidate.Evidence.Included || r.Rows[1].Candidate.Evidence.Included || r.After.Forecast.Days[0].Closing != 185 {
		t.Fatal("incorrect projection", err)
	}
	b.Discard(r.ID)
	if b.Snapshot().Version != "v" || len(b.Snapshot().Facts) != 0 {
		t.Fatal("premature update")
	}
	r, err = b.ReviewFacts(in)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := b.Import(ConfirmImport{r.ID, r.Version, "initial"})
	if err != nil || saved.Count != 2 || saved.Current.Forecast.Days[0].Closing != 185 {
		t.Fatal(err)
	}
	check := func() {
		replay := parse()
		if replay.Rows[0].Status != "registered" || replay.Rows[1].Status != "registered" || !replay.Rows[0].Candidate.Evidence.Included || replay.Rows[1].Candidate.Evidence.Included {
			t.Fatal("lost decision", replay)
		}
	}
	check()
	// 最新の基準日時を進めても、古いファイルから当時の判断を上書きしない。
	next, err := b.ReviewBasis(Rebase{Version: saved.Version, Balance: Balance{"2032-04-16T12:00:00+09:00", yen(185), "見本"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{next.ID, next.Version, "advance"}); err != nil {
		t.Fatal(err)
	}
	check()
	if _, err = b.ReviewFacts(in); !errors.Is(err, ErrStale) {
		t.Fatal("stale choice", err)
	}
	in.Version = b.Snapshot().Version
	if _, err = b.ReviewFacts(in); !errors.Is(err, ErrCandidate) {
		t.Fatal("wrong date", err)
	}
}

func TestBasisPastConfirmedWindow(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 90, AsOf: "2032-03-15T10:00:00+09:00", BalanceSource: "初期",
		Facts: []Fact{
			{ID: "late", Category: "追加収入", Date: "2032-03-19", Yen: yen(7), Confidence: "confirmed"},
			{ID: "included", Category: "交通費", Date: "2032-03-15", Yen: yen(-1), Confidence: "confirmed"},
			{ID: "pending", Category: "会費", Date: "2032-03-15", Yen: yen(-2), Confidence: "confirmed"},
			{ID: "manual/pay", Category: "固定費", Date: "2032-03-16", Yen: yen(-22), Confidence: "confirmed"},
			{ID: "due", Category: "手当", Date: "2032-03-20", Yen: yen(3), Confidence: "confirmed"},
			{ID: "later", Category: "書籍", Date: "2032-03-22", Yen: yen(-4), Confidence: "confirmed"},
			{ID: "unsure", Category: "返金", Date: "2032-03-18", Yen: nil, Confidence: "unknown"},
		},
		Evidence: map[string]Evidence{"included": {Source: "前回", Included: true}},
	}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	actual := Fact{ID: "csv/test", Category: "振替", Date: "2032-03-16", Yen: yen(-22), Confidence: "confirmed"}
	match, err := b.ReviewFacts(Intake{
		Version:   s.Version,
		Rows:      []Candidate{{Fact: actual, Select: true, Evidence: Evidence{Source: "bank/test"}}},
		Decisions: []Decision{{CSV: actual.ID, Scheduled: "manual/pay", Choice: "same"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{match.ID, s.Version, "match"}); err != nil {
		t.Fatal(err)
	}
	before := b.Snapshot()
	if before.linked["manual/pay"] != actual.ID {
		t.Fatal("照合に失敗")
	}
	in := Rebase{before.Version, Balance{"2032-03-20T10:00:00+09:00", yen(60), "残高"}, map[string]string{"due": "pending"}}
	r, err := b.ReviewBasis(in)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, f := range r.PastConfirmed {
		ids = append(ids, f.ID)
	}
	if !reflect.DeepEqual(ids, []string{"pending", "csv/test", "late"}) || r.PastConfirmed[1].Evidence.Source != "bank/test" ||
		len(r.PastPending) != 1 || r.PastPending[0].ID != "unsure" || len(r.Items) != 1 || r.Items[0].ID != "due" {
		t.Fatal(ids, r.PastPending, r.Items)
	}
	if r.After.Forecast.Days[0].Closing != 63 || r.After.Forecast.Days[2].Closing != 59 {
		t.Fatal("過去の入出金が再計上されています")
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("破棄後の保存値が変わりました")
	}
	r, err = b.ReviewBasis(in)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := b.Import(ConfirmImport{r.ID, before.Version, "advance"})
	if err != nil {
		t.Fatal(err)
	}
	next, err := b.ReviewBasis(Rebase{saved.Version, Balance{"2032-03-21T11:00:00+09:00", yen(63), "残高"}, nil})
	if err != nil || len(next.PastConfirmed) != 1 || next.PastConfirmed[0].ID != "due" || len(next.PastPending) != 0 {
		t.Fatal(err, next.PastConfirmed)
	}
}
