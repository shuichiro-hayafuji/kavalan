package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestRollingBasis(t *testing.T) {
	seed := Snapshot{Version: "seed", Start: "2031-09-15", End: "2032-03-14", Anchor: 15, Opening: 80,
		Facts:   []Fact{{"single", "一時金", "2032-03-18", yen(9), "confirmed"}},
		Budgets: []Budget{{"food", "食費", "2032-02-15", "2032-03-14", 29, 0, "daily", ""}},
	}
	backup := privateDir(t)
	book, err := OpenLocalBook(privateDir(t), backup, seed)
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := book.ReviewSchedule(ScheduleInput{Version: "seed", Rules: []Series{
		{ID: "fee", Category: "会費", First: "2032-02-29", Every: 1, Yen: -4, ByMonth: map[time.Month]int64{3: -8}},
		{ID: "pass", Category: "乗車券", Card: "A", First: "2032-03-01", Every: 3, Yen: -12, MonthsLater: 1, PaymentDay: 5},
		{ID: "ended", Category: "旧会費", First: "2032-02-28", Last: "2032-02-28", Every: 1, Yen: -3},
	}})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := book.Import(ConfirmImport{schedule.ID, "seed", "initial"})
	if err != nil {
		t.Fatal(err)
	}
	old := book.Snapshot()
	req := basisRequest{Rebase: Rebase{Version: saved.Version, Balance: Balance{"2032-03-14T15:00:00Z", yen(100), "見本"}}, SixPeriods: true}
	// 初回の更新は旧期間の末日まで。
	if _, err = book.reviewBasis(req); !errors.Is(err, ErrCandidate) {
		t.Fatal(err)
	}
	req.Balance.AsOf = "2032-02-15T10:00:00+09:00"
	fixed, err := book.ReviewBasis(req.Rebase)
	if err != nil || fixed.Extension != nil || len(fixed.After.Forecast.Periods) != 1 {
		t.Fatal(err)
	}
	book.Discard(fixed.ID)
	r, err := book.reviewBasis(req)
	if err != nil || r.Extension == nil {
		t.Fatal(err)
	}
	x := r.Extension
	if x.Start != "2032-03-15" || x.End != "2032-08-14" || len(r.After.Forecast.Periods) != 6 || !reflect.DeepEqual(x.BudgetGaps, []BudgetGap{{"食費", x.Start, x.End}}) {
		t.Fatal(x)
	}
	if len(x.Items) != 8 || x.Items[0].ID != "single" || *x.Items[1].Yen != -8 || x.Items[2].ID != "series/pass/2032-03" {
		t.Fatal(x.Items)
	}
	// 残高100、食費29、旧会費3、会費28、単発入金9、乗車券2回。
	if got := r.After.Forecast.Days[len(r.After.Forecast.Days)-1].Closing; got != 25 {
		t.Fatal(got)
	}
	book.Discard(r.ID)
	if !reflect.DeepEqual(old, book.Snapshot()) {
		t.Fatal("試算で保存値が変わりました")
	}
	r, err = book.reviewBasis(req)
	if err != nil {
		t.Fatal(err)
	}
	token := ConfirmImport{r.ID, r.Version, "advance"}
	saved, err = book.Import(token)
	if err != nil {
		t.Fatal(err)
	}
	if again, e := book.Import(token); e != nil || saved.Version != again.Version || !reflect.DeepEqual(again.BudgetGaps, x.BudgetGaps) {
		t.Fatal(e)
	}
	if _, err = book.reviewBasis(req); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	restored := openTest(t, privateDir(t), backup)
	state := restored.Snapshot()
	if state.End != x.End || !reflect.DeepEqual(state.Budgets, seed.Budgets) {
		t.Fatal(state.End, state.Budgets)
	}
	req.Version = saved.Version
	same, err := restored.reviewBasis(req)
	if err != nil || same.ID != "" || same.Extension != nil {
		t.Fatal(err)
	}
	req.Balance.AsOf = "2032-07-15T08:00:00+09:00"
	rr, err := restored.reviewBasis(req)
	if err != nil || rr.Extension == nil || rr.Extension.End != "2033-01-14" {
		t.Fatal(err)
	}
	if _, err = restored.Import(ConfirmImport{rr.ID, rr.Version, "next"}); err != nil {
		t.Fatal(err)
	}
	state = restored.Snapshot()
	ledger, err := state.Ledger()
	if err != nil || len(ledger.Periods) != 16 || ledger.Periods[0].Start != seed.Start || ledger.Periods[15].End != state.End {
		t.Fatal(err, len(ledger.Periods))
	}
	cash, err := state.Cashflow()
	if err != nil || len(cash.Required.Periods) != 6 || len(cash.BudgetGaps) != 1 || cash.BudgetGaps[0].Start != state.since() {
		t.Fatal(err)
	}
	if _, err = restored.ReviewSchedule(ScheduleInput{Version: state.Version, Bills: []Bill{{Card: "A", Payment: "2032-10-05", Amount: 12, Confirmed: true, Included: map[string]int64{"pass/2032-09": 12}}}}); err != nil {
		t.Fatal(err)
	}
}

func TestRollingMonthBoundary(t *testing.T) {
	for _, tc := range []struct{ day, end string }{
		{"2031-12-14", "2032-05-14"}, {"2031-12-15", "2032-06-14"}, {"2032-02-29", "2032-08-14"},
	} {
		s := Snapshot{Start: "2031-11-15", End: tc.day, ForecastStart: tc.day, Anchor: 15}
		x, err := s.extendPeriods()
		if err != nil || x == nil || x.End != tc.end || len(x.BudgetGaps) != 1 || x.BudgetGaps[0].Category != "" {
			t.Fatal(tc, x, err)
		}
	}
}

func TestGapsBetweenBudgets(t *testing.T) {
	s := Snapshot{Start: "2032-01-15", End: "2032-04-14", Budgets: []Budget{
		{Category: "食費", Start: "2032-03-15", End: "2032-03-20"},
		{Category: "食費", Start: "2032-01-15", End: "2032-02-14"},
		{Category: "食費", Start: "2032-02-01", End: "2032-02-29"},
		{Category: "日用品", Start: "2032-01-15", End: "2032-04-14"},
	}}
	if got := s.budgetGaps(); !reflect.DeepEqual(got, []BudgetGap{{"食費", "2032-03-01", "2032-03-14"}, {"食費", "2032-03-21", "2032-04-14"}}) {
		t.Fatal(got)
	}
}

func TestRollingHoldsUnresolvedPayment(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-02-15", End: "2032-03-14", Anchor: 15, Opening: 100,
		Facts:    []Fact{{"csv/account", "引落", "2032-03-19", yen(-11), "confirmed"}},
		Schedule: ScheduleData{Rules: []Series{{ID: "rent", Category: "固定費", First: "2032-03-19", Every: 1, Yen: -11}}}}
	book, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	before := book.Snapshot()
	req := basisRequest{Rebase: Rebase{Version: "v", Balance: Balance{"2032-03-01T10:00:00+09:00", yen(90), "見本"}}, SixPeriods: true}
	if r, e := book.reviewBasis(req); !errors.Is(e, ErrCandidate) || r.ID != "" || !reflect.DeepEqual(book.Snapshot(), before) {
		t.Fatal(e)
	}
	h := App(func(*http.Request, bool) (*Book, error) { return book, nil }, nil)
	raw, _ := json.Marshal(req)
	w := request(h, "facts/basis", string(raw))
	var blocked map[string]bool
	if w.Code != 422 || json.Unmarshal(w.Body.Bytes(), &blocked) != nil || !blocked["ExtensionBlocked"] {
		t.Fatal(w.Code, w.Body.String())
	}
	req.SixPeriods = false
	raw, _ = json.Marshal(req)
	w = request(h, "facts/basis", string(raw))
	var review RebaseReview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &review) != nil || review.ID == "" || review.Extension != nil {
		t.Fatal(w.Code)
	}

}

func TestRollingKeepsCardReview(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-02-15", End: "2032-03-14", Anchor: 15, Opening: 100}
	book, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	review, err := book.ReviewSchedule(ScheduleInput{Version: s.Version,
		Rules: []Series{{ID: "series", Category: "会費", First: "2032-03-25", Last: "2032-03-25", Every: 1, Yen: -11, Card: "X", MonthsLater: 1, PaymentDay: 5}},
		Bills: []Bill{{Card: "X", Payment: "2032-04-05", Confirmed: true, Amount: 20}}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := book.Import(ConfirmImport{review.ID, s.Version, "cards"})
	if err != nil {
		t.Fatal(err)
	}
	req := basisRequest{Rebase: Rebase{Version: v.Version, Balance: Balance{"2032-03-01T10:00:00+09:00", yen(90), "見本"}}, SixPeriods: true}
	r, err := book.reviewBasis(req)
	if err != nil || r.Extension == nil || len(r.Extension.Items) != 2 || r.Extension.Items[1].Confidence != "unknown" {
		t.Fatal(err)
	}
	days := r.After.Forecast.Days
	if days[len(days)-1].Closing != 70 {
		t.Fatal("確定請求と包含不明の明細の二重計上")
	}
}
