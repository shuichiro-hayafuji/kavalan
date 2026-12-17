package consult

import (
	"errors"
	"reflect"
	"testing"
)

func mealCommit(t *testing.T, b *Book, in Intake) Imported {
	t.Helper()
	before := b.Snapshot()
	in.Version = before.Version
	review, e := b.ReviewFacts(in)
	if e != nil || review.ID == "" || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("review", e, len(review.Pairs))
	}
	req := ConfirmImport{review.ID, review.Version, "op" + review.Version}
	saved, e := b.Import(req)
	if e != nil {
		t.Fatal(e)
	}
	again, e := b.Import(req)
	if e != nil || again.Version != saved.Version {
		t.Fatal("retry")
	}
	return saved
}
func lunch(photo string) Intake {
	p := Purchase{"lunch", "f", "2032-02-13", "card", "purchase/lunch", "bakery", 12}
	l := Lot{ID: "lot", PhotoID: photo, PurchaseID: p.ID, Bought: p.Use, Clock: "11:35", Items: []Food{{"bread", "パン", "個", 1000, yen(200)}, {"cake", "ケーキ", "個", 1000, nil}}}
	return Intake{Food: &FoodChange{Lot: &l, Meals: []Meal{{"m1", "bread", p.Use, "夜", 500, false}}}, Purchase: &PurchaseChange{Purchase: p, PaymentDate: "2032-02-15"}}
}
func TestReceiptBothOrders(t *testing.T) {
	for _, first := range []bool{false, true} {
		for _, automatic := range []bool{false, true} {
			b := spendingBook(t)
			photo := receiptImage(t)
			if _, err := b.SaveDay(DayChange{Date: "2032-02-13", OperationID: "photo", Photo: photo}); err != nil {
				t.Fatal(err)
			}
			food := lunch(sum(photo))
			if automatic {
				food.Food.Reference = &PaymentRef{"card_payment", "sample", "a"}
			}
			csvID := sourceID("card_payment", "sample", "a")
			csv := Intake{Rows: []Candidate{{Fact: Fact{ID: csvID, Category: "card", Date: "2032-02-15", Yen: yen(-12), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "card_payment/sample"}}}}
			a, z := food, csv
			if first {
				a, z = z, a
			}
			mealCommit(t, b, a)
			if !automatic {
				z.Version = b.Snapshot().Version
				r, e := b.ReviewFacts(z)
				if e != nil || r.ID != "" || len(r.Pairs) != 1 {
					t.Fatal("ambiguous", e)
				}
				z.Decisions = []Decision{{CSV: csvID, Scheduled: "purchase/lunch", Choice: "same"}}
			}
			z.Version = b.Snapshot().Version
			preview, err := b.ReviewFacts(z)
			if err != nil || len(preview.MatchedDebits) != 1 || preview.MatchedDebits[0].CSV.ID != csvID || preview.MatchedDebits[0].Scheduled.ID != "purchase/lunch" {
				t.Fatal("照合先を保存前に確認できません", err, preview.MatchedDebits)
			}
			mealCommit(t, b, z)
			mealCommit(t, b, Intake{Food: &FoodChange{Meals: []Meal{{"m2", "bread", "2032-02-14", "朝", 500, false}}}})
			s := b.Snapshot()
			if len(s.Purchases) != 1 || s.Budgets[0].Spent != 17 || s.linked["purchase/lunch"] != csvID {
				t.Fatal("duplicated purchase")
			}
			events, e := s.base()
			if e != nil {
				t.Fatal(e)
			}
			count := 0
			for _, f := range events {
				if f.Yen != nil && *f.Yen == -12 {
					count++
				}
			}
			if count != 1 {
				t.Fatal("duplicated debit", count)
			}
			week, e := s.MealWeek("2032-02-13")
			if e != nil || week.Kcal != 200 || week.Remaining["bread"] != 0 || week.Remaining["cake"] != 1000 || !week.Partial || week.Lots[0].PhotoID != sum(photo) || week.Lots[0].Clock != "11:35" {
				t.Fatal("week", week, e)
			}
			for _, d := range week.Days {
				if d.Date == "2032-02-13" || d.Date == "2032-02-14" {
					if d.Kcal != 100 {
						t.Fatal(d)
					}
				}
			}
			if _, e = b.ReviewFacts(Intake{Version: s.Version, Food: &FoodChange{Meals: []Meal{{"more", "bread", "2032-02-14", "朝", 1, false}}}}); !errors.Is(e, ErrCandidate) {
				t.Fatal("overuse")
			}
		}
	}
}
func TestMealsMissingAndCorrection(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	before := b.Snapshot()
	day := "2032-02-16"
	l := Lot{ID: "home", Bought: day, Items: []Food{{"home", "自宅", "食", 1000, nil}}}
	meals := []Meal{{"a", "", day, "朝", 0, true}, {"b", "home", day, "昼", 1000, false}, {"c", "", day, "夜", 0, true}}
	mealCommit(t, b, Intake{Food: &FoodChange{Lot: &l, Meals: meals}})
	s := b.Snapshot()
	week, e := s.MealWeek(day)
	if e != nil || !week.Days[0].Partial || len(week.Days[0].Missing) != 0 || week.Days[0].Meals[1].Skipped || !reflect.DeepEqual(before.Facts, s.Facts) || len(s.Purchases) != 0 {
		t.Fatal("unknown", e)
	}
	l.Items[0].Kcal = yen(317)
	mealCommit(t, b, Intake{Food: &FoodChange{Lot: &l}})
	b = openTest(t, privateDir(t), z)
	week, e = b.Snapshot().MealWeek(day)
	if e != nil || week.Days[0].Partial || week.Days[0].Kcal != 317 || !week.Partial {
		t.Fatal("skipped or missing", e)
	}
	for _, m := range []Meal{{"x", "", day, "昼", 0, true}, {"x", "home", day, "間食", 0, false}, {"x", "home", "2032-02-15", "間食", 100, false}, {"x", "", day, "夜", 0, true}} {
		if _, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Food: &FoodChange{Meals: []Meal{m}}}); !errors.Is(e, ErrCandidate) {
			t.Fatal("invalid meal", m)
		}
	}
	mealCommit(t, b, Intake{Food: &FoodChange{Remove: []string{"a", "b"}}})
	week, _ = b.Snapshot().MealWeek(day)
	if week.Kcal != 0 || !week.Days[0].Partial || week.Remaining["home"] != 1000 {
		t.Fatal("stock")
	}
}
func TestMealWithoutOriginalAndDuplicate(t *testing.T) {
	b := spendingBook(t)
	in := lunch("missing")
	in.Version = b.Snapshot().Version
	if _, e := b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("unknown photo")
	}
	photo := receiptImage(t)
	if _, e := b.SaveDay(DayChange{Date: "2032-02-13", OperationID: "photo", Photo: photo}); e != nil {
		t.Fatal(e)
	}
	mealCommit(t, b, lunch(sum(photo)))
	in = Intake{Version: b.Snapshot().Version, Food: &FoodChange{Lot: &Lot{ID: "other", Bought: "2032-02-13", PhotoID: sum(photo), Items: []Food{{"x", "別", "個", 1000, nil}}}}}
	if _, e := b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("reused photo")
	}
}

func TestItemPricesAreEvidenceOnly(t *testing.T) {
	b := spendingBook(t)
	in := lunch("")
	in.Version = b.Snapshot().Version
	for _, prices := range []map[string]int64{{"bread": -1}, {"bread": 1000000000}, {"unknown": 1}} {
		in.Food.Lot.Prices = prices
		if _, err := b.ReviewFacts(in); !errors.Is(err, ErrCandidate) {
			t.Fatal("invalid price", err)
		}
	}
	in.Food.Lot.Prices = map[string]int64{"bread": 8, "cake": 5}
	mealCommit(t, b, in)
	in.Food.Lot.Prices["bread"] = 10
	s := b.Snapshot()
	w, err := s.MealWeek("2032-02-13")
	if err != nil || w.Lots[0].Prices["bread"] != 8 || len(s.Purchases) != 1 || s.Budgets[0].Spent != 17 {
		t.Fatal("price changed purchase or receipt", err)
	}
	w.Lots[0].Prices["bread"] = 11
	again, _ := b.Snapshot().MealWeek("2032-02-13")
	if again.Lots[0].Prices["bread"] != 8 {
		t.Fatal("shared prices")
	}
}

func TestMealWithoutFoodBudget(t *testing.T) {
	s := Snapshot{Version: "v1", Start: "2034-12-15", ForecastStart: "2035-01-02", End: "2035-01-14", Anchor: 15, Opening: 500, AsOf: "2035-01-02T08:00:00+09:00", BalanceSource: "test"}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := b.Snapshot().Ledger()
	if e != nil || ledger.Budgets == nil || len(ledger.Budgets) != 0 || ledger.ForecastStart != s.ForecastStart || ledger.Periods[0].Start != s.Start {
		t.Fatal(e, ledger)
	}
	in := lunch("")
	in.Food.Lot.Bought = "2034-12-14"
	in.Food.Meals[0].Date = "2035-01-03"
	in.Purchase.Purchase.Use = in.Food.Lot.Bought
	in.Purchase.PaymentDate = "2035-01-10"
	in.Version = s.Version
	if _, e := b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
	in.Purchase = nil
	in.Food.Lot.PurchaseID = ""
	in.Food.Lot.Prices = map[string]int64{"bread": 12}
	mealCommit(t, b, in)
	after := b.Snapshot()
	week, e := after.MealWeek("2035-01-03")
	if e != nil || week.Kcal != 100 || week.Remaining["bread"] != 500 || week.Lots[0].Prices["bread"] != 12 || len(after.Purchases) != 0 || len(after.Facts) != 0 || after.Opening != s.Opening {
		t.Fatal(e, week.Kcal)
	}
}

func TestReceiptChoiceSameDaySameAmount(t *testing.T) {
	b := spendingBook(t)
	photo := receiptImage(t)
	if _, err := b.SaveDay(DayChange{Date: "2032-02-13", OperationID: "photo", Photo: photo}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"a", "b"} {
		p := Purchase{ID: id, BudgetID: "f", Use: "2032-02-13", Method: "card", PaymentID: "purchase/" + id, Label: "昼食", Amount: 12}
		mealCommit(t, b, Intake{Purchase: &PurchaseChange{Purchase: p, PaymentDate: []string{"2032-02-15", "2032-02-16"}[i], Distinct: i > 0}})
	}
	csv := Candidate{Fact: Fact{ID: "csv/b", Category: "引落明細", Date: "2032-02-16", Yen: yen(-12), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "銀行"}}
	mealCommit(t, b, Intake{Rows: []Candidate{csv}, Decisions: []Decision{{CSV: "csv/b", Scheduled: "purchase/b", Choice: "same"}}})
	before := b.Snapshot()
	ledger, err := before.Ledger()
	if err != nil || ledger.Linked["purchase/b"] != "csv/b" || ledger.Automatic["purchase/a"].Date != "2032-02-15" {
		t.Fatal(err)
	}
	in := lunch(sum(photo))
	in.Version = before.Version
	if _, err := b.ReviewFacts(in); !errors.Is(err, ErrCandidate) {
		t.Fatal("unconfirmed duplicate", err)
	}
	in.Purchase = nil
	in.Food.Lot.PurchaseID = "b"
	in.Food.Meals[0].Date = "2032-02-14"
	mealCommit(t, b, in)
	after := b.Snapshot()
	updated, err := after.Ledger()
	updated.Version = ledger.Version
	if err != nil || !reflect.DeepEqual(ledger, updated) || !reflect.DeepEqual(before.Facts, after.Facts) {
		t.Fatal("existing payment changed", err)
	}
	week, err := after.MealWeek("2032-02-14")
	if err != nil || len(week.Lots) != 1 || week.Lots[0].PurchaseID != "b" || week.Lots[0].PhotoID != sum(photo) || week.Lots[0].Clock != "11:35" || week.Kcal != 100 || week.Remaining["bread"] != 500 || after.Food.Meals[0].Date != "2032-02-14" {
		t.Fatal("lost meal", err)
	}
	again := Intake{Version: after.Version, Food: &FoodChange{Lot: &Lot{ID: "new", Bought: "2032-02-13", PurchaseID: "b", Items: []Food{{"new", "パン", "個", 1000, nil}}}}}
	if _, err := b.ReviewFacts(again); !errors.Is(err, ErrCandidate) {
		t.Fatal("linked twice", err)
	}
	again.Food.Lot.PurchaseID = "a"
	mealCommit(t, b, again)
	next := lunch("")
	next.Version = b.Snapshot().Version
	next.Food.Lot.ID = "third"
	next.Food.Lot.Items = []Food{{"third", "パン", "個", 1000, nil}}
	next.Food.Meals = nil
	if _, err := b.ReviewFacts(next); !errors.Is(err, ErrCandidate) {
		t.Fatal("missing distinct confirmation", err)
	}
	next.Purchase.Distinct = true
	mealCommit(t, b, next)
	if len(b.Snapshot().Purchases) != 3 {
		t.Fatal("distinct purchase")
	}
}

func TestLatePurchaseLink(t *testing.T) {
	b := spendingBook(t)
	photo := receiptImage(t)
	if _, e := b.SaveDay(DayChange{Date: "2032-02-13", OperationID: "photo", Photo: photo}); e != nil {
		t.Fatal(e)
	}
	food := lunch(sum(photo))
	p := food.Purchase
	food.Purchase = nil
	food.Food.Lot.PurchaseID = ""
	food.Food.Lot.Prices = map[string]int64{"bread": 12}
	food.Food.Meals = append(food.Food.Meals, Meal{"m2", "bread", "2032-02-14", "朝", 500, false}, Meal{"m3", "cake", "2032-02-14", "夜", 1000, false})
	mealCommit(t, b, food)
	mealCommit(t, b, Intake{Purchase: p})
	other := Purchase{ID: "other", BudgetID: "f", Use: "2032-02-14", Method: "card", PaymentID: "purchase/other", Label: "翌日", Amount: 11}
	mealCommit(t, b, Intake{Purchase: &PurchaseChange{Purchase: other, PaymentDate: "2032-02-16"}})
	before := b.Snapshot()
	link := func(lot, purchase string) Intake {
		return Intake{Version: before.Version, Food: &FoodChange{Link: &FoodLink{LotID: lot, PurchaseID: purchase}}}
	}
	in := link("lot", "lunch")
	mixed := link("lot", "lunch")
	mixed.Food.Remove = []string{"m1"}
	together := link("lot", "lunch")
	together.Purchase = p
	forged := before.Food.Lots[0]
	forged.PurchaseID = "lunch"
	for _, bad := range []Intake{mixed, together, link("lot", ""), link("lot", "missing"), link("lot", "other"), link("none", "lunch"), {Version: before.Version, Food: &FoodChange{Lot: &forged}}} {
		if _, e := b.ReviewFacts(bad); !errors.Is(e, ErrCandidate) {
			t.Fatal("invalid link", e)
		}
	}
	r, e := b.ReviewFacts(in)
	if e != nil || r.ID == "" || !reflect.DeepEqual(r.Before, r.After) {
		t.Fatal(e)
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("changed before confirmation")
	}
	mealCommit(t, b, in)
	if _, e := b.ReviewFacts(in); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	after := b.Snapshot()
	in.Version = after.Version
	if _, e := b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("reused link", e)
	}
	before.Version = after.Version
	before.Food.Lots[0].PurchaseID = "lunch"
	if !reflect.DeepEqual(before, after) {
		t.Fatal("only the purchase reference may change")
	}
}

func TestCorrectFoodLink(t *testing.T) {
	b := spendingBook(t)
	photo := receiptImage(t)
	if _, err := b.SaveDay(DayChange{Date: "2032-02-13", OperationID: "photo", Photo: photo}); err != nil {
		t.Fatal(err)
	}
	in := lunch(sum(photo))
	in.Food.Lot.Prices = map[string]int64{"bread": 9}
	in.Food.Reference = &PaymentRef{"card_payment", "sample", "a"}
	mealCommit(t, b, in)
	csvID := sourceID("card_payment", "sample", "a")
	mealCommit(t, b, Intake{Rows: []Candidate{{Fact: Fact{ID: csvID, Category: "card", Date: "2032-02-15", Yen: yen(-12), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "card_payment/sample"}}}})
	for _, id := range []string{"other", "taken", "later"} {
		use := "2032-02-13"
		if id == "later" {
			use = "2032-02-14"
		}
		p := Purchase{ID: id, Use: use, Amount: 2, BudgetID: "f", PaymentID: "purchase/" + id, Method: "card", Label: "テスト"}
		mealCommit(t, b, Intake{Purchase: &PurchaseChange{Purchase: p, PaymentDate: "2032-02-16", Distinct: true}})
	}
	mealCommit(t, b, Intake{Food: &FoodChange{Lot: &Lot{ID: "busy", PurchaseID: "taken", Bought: "2032-02-13", Items: []Food{{"drink", "お茶", "本", 1000, nil}}}}})
	before := b.Snapshot()
	if before.linked["purchase/lunch"] != csvID {
		t.Fatal("missing bank link")
	}
	change := func(from, to string, unlink bool) Intake {
		return Intake{Version: b.Snapshot().Version, Food: &FoodChange{Link: &FoodLink{LotID: "lot", PreviousID: from, PurchaseID: to, Unlink: unlink}}}
	}
	for _, bad := range []Intake{
		change("", "other", false), change("lunch", "", false), change("other", "", true),
		change("lunch", "lunch", false), change("lunch", "other", true), change("lunch", "taken", false),
		change("lunch", "later", false), change("lunch", "missing", false),
	} {
		if _, e := b.ReviewFacts(bad); !errors.Is(e, ErrCandidate) {
			t.Fatal(*bad.Food.Link, e)
		}
	}
	check := func(id string) {
		t.Helper()
		after := b.Snapshot()
		before.Version = after.Version
		before.Food.Lots[0].PurchaseID = id
		if !reflect.DeepEqual(before, after) {
			t.Fatal("unexpected change", id)
		}
	}
	review, err := b.ReviewFacts(change("lunch", "", true))
	if err != nil || review.ID == "" {
		t.Fatal(err)
	}
	check("lunch")
	mealCommit(t, b, change("lunch", "other", false))
	check("other")
	if _, e := b.Import(ConfirmImport{review.ID, review.Version, "stale"}); e == nil {
		t.Fatal("stale unlink")
	}
	check("other")
	mealCommit(t, b, change("other", "", true))
	check("")
	mealCommit(t, b, change("", "lunch", false))
	check("lunch")
}

func TestMoveServingIntoSkippedSlot(t *testing.T) {
	b := openTest(t, privateDir(t), privateDir(t))
	in := lunch("")
	in.Food.Meals = append(in.Food.Meals, Meal{"skip", "", "2032-02-16", "昼", 0, true})
	mealCommit(t, b, in)
	before := b.Snapshot()
	move := in.Food.Meals[0]
	move.Date = "2032-02-16"
	move.Slot = "昼"
	move.Units = 750
	change := Intake{Version: before.Version, Food: &FoodChange{Meals: []Meal{move}}}
	if _, err := b.ReviewFacts(change); !errors.Is(err, ErrCandidate) || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("skipped slot", err)
	}
	change.Food.Meals[0].Slot = "間食"
	mealCommit(t, b, change)
	after := b.Snapshot()
	if !reflect.DeepEqual(before.Purchases, after.Purchases) || !reflect.DeepEqual(before.Facts, after.Facts) || !reflect.DeepEqual(before.Food.Lots, after.Food.Lots) {
		t.Fatal("purchase changed")
	}
	if len(after.Food.Meals) != 2 || after.Food.Meals[0] != change.Food.Meals[0] || after.Food.Meals[1] != before.Food.Meals[1] {
		t.Fatal("other serving changed")
	}
}

func TestReceiptReferenceConflict(t *testing.T) {
	for _, receiptFirst := range []bool{false, true} {
		for _, wrongDate := range []bool{false, true} {
			b := spendingBook(t)
			food := lunch("")
			food.Food.Reference = &PaymentRef{"card_payment", "sample", "receipt-ref"}
			id := sourceID("card_payment", "sample", "receipt-ref")
			f := Fact{ID: id, Category: "見本", Date: "2032-02-15", Yen: yen(-13), Confidence: "confirmed"}
			if wrongDate {
				f.Date = "2032-02-16"
				f.Yen = yen(-12)
			}
			csv := Intake{Rows: []Candidate{{Fact: f, Select: true, Evidence: Evidence{Source: "card_payment/sample"}}}}
			a, z := csv, food
			if receiptFirst {
				a, z = z, a
			}
			mealCommit(t, b, a)
			before := b.Snapshot()
			z.Version = before.Version
			r, e := b.ReviewFacts(z)
			if e != nil || r.ID != "" || len(r.Pairs) != 1 || r.Pairs[0].CanLink || r.Pairs[0].Scheduled.ID != "purchase/lunch" {
				t.Fatal("conflict", e, r.Pairs)
			}
			z.Decisions = []Decision{{CSV: id, Scheduled: "purchase/lunch", Choice: "same"}}
			if _, e = b.ReviewFacts(z); !errors.Is(e, ErrCandidate) || !reflect.DeepEqual(before, b.Snapshot()) {
				t.Fatal("forced link", e)
			}
			z.Decisions[0].Choice = "distinct"
			mealCommit(t, b, z)
			s := b.Snapshot()
			if s.linked["purchase/lunch"] != "" || len(s.Food.Refs) != 0 || len(s.Purchases) != 1 || len(s.Food.Meals) != 1 {
				t.Fatal("distinct")
			}
		}
	}
}

func TestReceiptReferenceChangedAfterLink(t *testing.T) {
	b := spendingBook(t)
	food := lunch("")
	food.Food.Reference = &PaymentRef{"card_payment", "sample", "changed"}
	mealCommit(t, b, food)
	id := sourceID("card_payment", "sample", "changed")
	row := Candidate{Fact: Fact{ID: id, Category: "見本", Date: "2032-02-15", Yen: yen(-12), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "card_payment/sample"}}
	mealCommit(t, b, Intake{Rows: []Candidate{row}})
	before := b.Snapshot()
	if before.linked["purchase/lunch"] != id {
		t.Fatal("not matched")
	}
	row.Fact.Yen = yen(-13)
	change := Intake{Version: before.Version, Rows: []Candidate{row}}
	r, err := b.ReviewFacts(change)
	if err != nil || r.ID != "" || len(r.Pairs) != 1 || r.Pairs[0].CanLink {
		t.Fatal(err, r.Pairs)
	}
	change.Decisions = []Decision{{CSV: id, Scheduled: "purchase/lunch", Choice: "distinct"}}
	mealCommit(t, b, change)
	row.Fact.Yen = yen(-12)
	r, err = b.ReviewFacts(Intake{Version: b.Snapshot().Version, Rows: []Candidate{row}})
	if err != nil || r.ID != "" || len(r.Pairs) != 1 || !r.Pairs[0].CanLink {
		t.Fatal("古い指定が再適用されました", err, r.Pairs)
	}
}

func TestReceiptReferenceReview(t *testing.T) {
	for _, tc := range []struct {
		ref, decision, status string
		amount                int64
		linked                bool
	}{
		{"a", "", "matched", -12, true},
		{"b", "same", "released", -12, true},
		{"a", "distinct", "released", -13, false},
		{"b", "distinct", "pending", -12, false},
		{"b", "", "pending", -13, false},
		{"", "same", "", -12, true},
	} {
		t.Run(tc.ref+"-"+tc.decision+"-"+tc.status, func(t *testing.T) {
			b := spendingBook(t)
			id := sourceID("card_payment", "sample", "a")
			mealCommit(t, b, Intake{Rows: []Candidate{{Fact: Fact{ID: id, Category: "見本", Date: "2032-02-15", Yen: yen(tc.amount), Confidence: "confirmed"}, Select: true, Evidence: Evidence{Source: "card_payment/sample"}}}})
			before := b.Snapshot()
			in := lunch("")
			in.Version = before.Version
			if tc.ref != "" {
				in.Food.Reference = &PaymentRef{"card_payment", "sample", tc.ref}
			}
			if tc.decision != "" {
				in.Decisions = []Decision{{CSV: id, Scheduled: "purchase/lunch", Choice: tc.decision}}
			}
			r, err := b.ReviewFacts(in)
			if err != nil || r.ID == "" || r.ReceiptReference != tc.status || (len(r.MatchedDebits) == 1) != tc.linked || !reflect.DeepEqual(before, b.Snapshot()) {
				t.Fatal(err, r.ReceiptReference, r.MatchedDebits)
			}
			mealCommit(t, b, in)
			s := b.Snapshot()
			keep := tc.status == "pending" || tc.status == "matched"
			if (s.linked["purchase/lunch"] == id) != tc.linked || (len(s.Food.Refs) > 0) != keep || len(s.Food.Meals) != 1 {
				t.Fatal("照合先または指定の保存結果が確認内容と違います")
			}
		})
	}
}

func TestMealTransfer(t *testing.T) {
	for _, method := range []string{"charge", "atm"} {
		t.Run(method, func(t *testing.T) {
			b := spendingBook(t)
			original := b.Snapshot()
			flow, e := original.Cashflow()
			if e != nil {
				t.Fatal(e)
			}
			in := lunch("")
			in.Version = original.Version
			in.Purchase.PaymentDate = ""
			in.Purchase.Purchase.Method = method
			in.Purchase.Purchase.PaymentID = method
			in.Purchase.Purchase.Amount = 16
			if _, e := b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
				t.Fatal("上限超過", e)
			}
			in.Purchase.Purchase.Amount = 9
			in.Food.Reference = &PaymentRef{"bank", "sample", "id"}
			if _, e := b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
				t.Fatal("照合の重複", e)
			}
			in.Food.Reference = nil
			mealCommit(t, b, in)
			mealCommit(t, b, Intake{Food: &FoodChange{Meals: []Meal{{"m2", "bread", "2032-02-14", "朝", 500, false}}}})
			s := b.Snapshot()
			after, e := s.Cashflow()
			if e != nil || !reflect.DeepEqual(after.Required.Days, flow.Required.Days) || !reflect.DeepEqual(s.Facts, original.Facts) || s.Budgets[0].Spent != original.Budgets[0].Spent+9 || len(s.Purchases) != 1 || s.Purchases[0].PaymentID != method {
				t.Fatal(e, s.Purchases)
			}
			week, e := s.MealWeek("2032-02-13")
			if e != nil || week.Kcal != 200 || week.Remaining["bread"] != 0 {
				t.Fatal(e, week)
			}
		})
	}
}

func mealBillFixture(t *testing.T) Snapshot {
	t.Helper()
	s := splitInvoiceFixture(t)
	s.linked = nil
	s.Facts[len(s.Facts)-1].ID = "csv/bank"
	if pairs, e := s.reconcileRows([]Decision{{CSV: "csv/bank", Scheduled: s.Facts[0].ID, Choice: "same"}}, map[string]bool{"csv/bank": true}); e != nil || len(pairs) > 0 {
		t.Fatal(e, pairs)
	}
	return s
}
func TestMealBill(t *testing.T) {
	s := mealBillFixture(t)
	s.Budgets[0].Category = "食費"
	s.Schedule.PostponementFees = map[string]int64{s.Facts[0].ID: 2}
	ledger, e := s.Ledger()
	if e != nil || len(ledger.BillOptions) != 2 {
		t.Fatal(e, ledger.BillOptions)
	}
	first, second := ledger.BillOptions[0], ledger.BillOptions[1]
	if first.ID != s.Facts[0].ID || first.Remaining != 29 || second.Remaining != 0 {
		t.Fatal(first, second)
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	flow, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	in := lunch("")
	in.Version = s.Version
	in.Purchase.PaymentDate = ""
	in.Purchase.Purchase.PaymentID = second.ID
	if _, e = b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("割当済み", e)
	}
	in.Purchase.Purchase.PaymentID = first.ID
	mealCommit(t, b, in)
	saved := b.Snapshot()
	after, e := saved.Cashflow()
	if e != nil || !reflect.DeepEqual(flow.Required.Days, after.Required.Days) || !reflect.DeepEqual(saved.Facts, s.Facts) || saved.Budgets[0].Spent != s.Budgets[0].Spent+12 {
		t.Fatal("二重の出金", e)
	}
	updated, e := saved.Ledger()
	if e != nil || updated.BillOptions[0].Remaining != 17 || updated.Linked[first.ID] != "csv/bank" || saved.Food.Lots[0].PurchaseID != "lunch" {
		t.Fatal(e, updated.BillOptions)
	}
}

func TestMealSeparateBill(t *testing.T) {
	s := mealBillFixture(t)
	s.Budgets[0].Category = "食費"
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	in := lunch("")
	in.Version = s.Version
	in.Purchase.PaymentDate = "2032-02-18"
	if _, e = b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("同月の確認なし", e)
	}
	in.Purchase.SeparateBill = true
	mealCommit(t, b, in)
	after := b.Snapshot()
	ledger, e := after.Ledger()
	if e != nil || ledger.BillOptions[0].Remaining != 31 || len(after.Facts) != len(s.Facts)+1 || ledger.Automatic["purchase/lunch"].Date != "2032-02-18" {
		t.Fatal(e, ledger.BillOptions)
	}
}
