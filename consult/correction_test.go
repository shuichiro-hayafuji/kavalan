package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestCorrectionAcrossDevices(t *testing.T) {
	p, z, w := privateDir(t), privateDir(t), privateDir(t)
	b, e := OpenWitnessedBook(p, z, w, spendingBook(t).Snapshot())
	if e != nil {
		t.Fatal(e)
	}
	const date = "2032-02-13"
	mealCommit(t, b, lunch(""))
	if _, e := b.SaveDay(DayChange{Date: date, OperationID: "day", Grams: 60000}); e != nil {
		t.Fatal(e)
	}
	requestFor := func(text string) correction {
		day, e := b.Day(date)
		if e != nil {
			t.Fatal(e)
		}
		return correction{Date: date, Text: text, Version: day.Version, Revision: day.Revision}
	}
	old := requestFor("夜のパンを0.1個に")
	var retry []correction
	for _, text := range []string{"体重を62.375kgに直して", "夜のパンを0.75個に", "bakeryの支出を14円に訂正して"} {
		q := requestFor(text)
		result, e := b.correct(q)
		if e != nil || !result.Applied {
			t.Fatal(text, result, e)
		}
		retry = append(retry, q)
	}
	if _, e := b.correct(old); !errors.Is(e, ErrStale) {
		t.Fatal("stale", e)
	}
	fresh := privateDir(t)
	if _, e = RestoreWitnessed(fresh, z, w); e != nil {
		t.Fatal(e)
	}
	other, e := OpenWitnessedBook(fresh, z, w, Snapshot{})
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range retry {
		if r, e := other.correct(q); e != nil || !r.Applied {
			t.Fatal("retry", r, e)
		}
	}
	day, _ := other.Day(date)
	s := other.Snapshot()
	if day.Grams != 62375 || day.Revision != 2 || s.Food.Meals[0].Units != 750 || s.Purchases[0].Amount != 14 || s.Budgets[0].Spent != 19 || other.journal.sequence != 6 {
		t.Fatal("incorrect restored records")
	}
	view, e := s.Ledger()
	payment := view.Automatic["purchase/lunch"]
	if e != nil || payment.Date != "2032-02-15" || payment.Yen == nil || *payment.Yen != -14 {
		t.Fatal("payment", e)
	}
}

func TestCorrectionClarification(t *testing.T) {
	b := spendingBook(t)
	seed := lunch("")
	seed.Food.Meals = append(seed.Food.Meals, Meal{"extra", "bread", "2032-02-13", "朝", 200, false})
	mealCommit(t, b, seed)
	before := b.Snapshot()
	q := correction{Text: "パンを0.3個にして", Version: before.Version, Date: "2032-02-13"}
	r, e := b.correct(q)
	if e != nil || r.Applied || len(r.Options) != 2 || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal(r, e)
	}
	q.Target = "other"
	if _, e := b.correct(q); !errors.Is(e, ErrStale) {
		t.Fatal("invalid selection")
	}
	q.Target = r.Options[1].Key
	if x, e := b.correct(q); e != nil || !x.Applied {
		t.Fatal(x, e)
	}
	after := b.Snapshot()
	if after.Food.Meals[0].Units != 500 || after.Food.Meals[1].Units != 300 || !reflect.DeepEqual(after.Purchases, before.Purchases) {
		t.Fatal("wrong target")
	}
	for _, text := range []string{"夜のパンを0.8個に", "体重を61kgに", "朝のパンを0個に", "夜のパンを0.4個にしないで", "昨日の体重を60kgに", "bakeryの支出を14円に？", "bakeryの支出を0円に", "夜のパンを0.2個に、朝のパンを0.3個に"} {
		r, e := b.correct(correction{Text: text, Date: q.Date, Version: after.Version})
		if e != nil || r.Applied || r.Message == "" || !reflect.DeepEqual(b.Snapshot(), after) {
			t.Fatal(text, r, e)
		}
	}
}

func TestCorrectionHTTP(t *testing.T) {
	b := testBook(t)
	q := correction{Version: b.Snapshot().Version, Date: "2032-02-13", Text: "体重を65kgに", Revision: 1}
	if _, e := b.SaveDay(DayChange{Date: q.Date, Grams: 66000, OperationID: "init"}); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(q)
	authorized := false
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if !write || !authorized {
			return nil, ErrUnauthorized
		}
		return b, nil
	}, nil)
	if res := request(h, "corrections", string(raw)); res.Code != 401 {
		t.Fatal(res.Code)
	}
	d, _ := b.Day(q.Date)
	if d.Grams != 66000 {
		t.Fatal("unauthorized change")
	}
	authorized = true
	if res := request(h, "corrections", string(raw)); res.Code != 200 || !strings.Contains(res.Body.String(), `"Applied":true`) {
		t.Fatal(res.Code, res.Body)
	}
	if res := request(h, "corrections", strings.Replace(string(raw), "65kg", "64kg", 1)); res.Code != 409 {
		t.Fatal(res.Code)
	}
}

func TestCorrectionLinkedPurchase(t *testing.T) {
	b := spendingBook(t)
	food := lunch("")
	food.Food.Reference = &PaymentRef{"card_payment", "sample", "a"}
	mealCommit(t, b, food)
	id := sourceID("card_payment", "sample", "a")
	mealCommit(t, b, Intake{Rows: []Candidate{{Fact: Fact{ID: id, Category: "card", Date: "2032-02-15", Yen: yen(-12), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "card_payment/sample"}}}})
	before := b.Snapshot()
	r, e := b.correct(correction{Date: "2032-02-13", Version: before.Version, Text: "bakeryの支出を14円に"})
	if e != nil || r.Applied || !strings.Contains(r.Message, "照合済み") || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal(r, e)
	}
}

func TestCorrectionIndistinguishable(t *testing.T) {
	b := spendingBook(t)
	mealCommit(t, b, lunch(""))
	for _, id := range []string{"a", "b"} {
		p := Purchase{id, "f", "2032-02-13", "debit", "purchase/" + id, "bakery", 9}
		mealCommit(t, b, Intake{Purchase: &PurchaseChange{Purchase: p, Distinct: true}})
	}
	before := b.Snapshot()
	for _, key := range []string{"", sum([]byte("purchase/a"))} {
		r, e := b.correct(correction{Date: "2032-02-13", Version: before.Version, Text: "bakeryの支出を14円に", Target: key})
		if e != nil || r.Applied || len(r.Options) > 0 || !strings.Contains(r.Message, "区別") || !reflect.DeepEqual(before, b.Snapshot()) {
			t.Fatal(r, e)
		}
	}
}
