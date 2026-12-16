package main

import (
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// BillingCheck --demo --risk と同じ利用と確定請求を、テスト専用の家計に順に登録する。
func uiBook(t *testing.T, name string) *consult.Book {
	t.Helper()
	if name == "testFinalPay" {
		b := payrollBook(t)
		t.Cleanup(func() {
			r := b.Snapshot().Schedule.Rules
			if len(r) != 1 || r[0].ID != "salary" || r[0].Last != "2032-06-15" {
				t.Fatal(r)
			}
		})
		return b
	}
	if name == "testSeparatePay" {
		b := payrollBook(t)
		t.Cleanup(func() {
			snap := b.Snapshot()
			count := 0
			for _, f := range snap.Facts {
				if f.Category == "給与" && f.Date == "2032-04-15" {
					count++
				}
			}
			if count != 2 || len(snap.Schedule.Rules) != 1 || len(snap.Schedule.Rules[0].Exceptions) != 0 {
				t.Fatal(count, snap.Schedule.Rules)
			}
		})
		return b
	}
	if name == "testRecurringNetPay" {
		b := payrollBook(t)
		t.Cleanup(func() { checkPayroll(t, b) })
		return b
	}
	s := sample()
	if name == "testChatFactWindow" {
		s.Facts = nil
	}
	if name == "testMonthlySeasonal" {
		s.Evidence = map[string]consult.Evidence{}
		for i, date := range []string{"2031-12-22", "2032-01-22", "2032-02-22"} {
			id := "csv/" + date
			n := []int64{-310, -700, -310}[i]
			s.Facts = append(s.Facts, consult.Fact{ID: id, Date: date, Category: "見本会費", Yen: &n, Confidence: "confirmed"})
			s.Evidence[id] = consult.Evidence{Source: "bank/main", Included: true}
		}
	}
	if name == "testRedistribute" || name == "testHoldAmount" {
		s.Budgets = append(s.Budgets, consult.Budget{ID: "travel", Category: "交通費", Start: s.Start, End: "2032-04-14", Mode: "hold", Limit: 5300, Spent: 400})
	}
	if name == "testExistingHold" {
		s.Budgets = append(s.Budgets, consult.Budget{ID: "travel", Category: "交通費", Start: s.Start, End: "2032-04-14", Mode: "unknown", Limit: 5300, Spent: 400})
	}
	if name == "testPaymentMixPair" || name == "testPurchaseCapacity" {
		pairSpendingSample(&s)
	}
	if name == "testPaymentMix" {
		mixedSpendingSample(&s)
	}
	if name == "testIncomeOverlap" {
		b, err := consult.NewBook(s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			snap := b.Snapshot()
			if len(snap.Schedule.Rules) != 1 || !snap.Schedule.Rules[0].Exceptions["2032-04"].Skip || len(snap.Facts) != len(s.Facts)+1 {
				t.Fatal(snap.Schedule.Rules)
			}
		})
		return b
	}
	if name == "testCashPending" || name == "testChatPendingEdit" || name == "testReaskThrough" || name == "testPendingConflict" {
		s.Facts = append(s.Facts, consult.Fact{ID: "missing", Category: "追加収入", Date: "2032-04-10", Confidence: "unknown"})
		book, e := consult.NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			now := book.Snapshot()
			if len(now.Facts) != len(s.Facts) {
				t.Error("新規追加になっています")
			}
			for _, f := range now.Facts {
				if f.ID == "pending" && (f.Date != "" || f.Confidence != "unknown") {
					t.Error("別の予定を変更しています")
				}
				if f.ID != "missing" {
					continue
				}
				if name == "testPendingConflict" {
					if f.Yen != nil || f.Date != "2032-04-10" || f.Confidence != "unknown" {
						t.Error("競合した予定が書き換わっています")
					}
				} else if f.Yen == nil || *f.Yen != 7000 || f.Date != "2032-04-10" || f.Confidence != "estimated" {
					t.Error("選択した予定の更新が不正です")
				}
			}
		})
		return book
	}
	if name == "testBalanceExpenseFunding" || name == "testBalanceExpenseQuestion" {
		n := int64(-700)
		s.Facts = append(s.Facts,
			consult.Fact{ID: "inside", Category: "期限当日", Date: "2032-04-14", Yen: &n, Confidence: "unknown"},
			consult.Fact{ID: "outside", Category: "期限後", Date: "2032-04-15", Yen: &n, Confidence: "unknown"})
	}
	if name == "testExpenseFunding" || name == "testExpenseComparison" || name == "testExpenseConsultation" {
		n := int64(-20000)
		s.Facts = append(s.Facts, consult.Fact{ID: "trial", Category: "更新料", Date: "2032-09-14", Yen: &n, Confidence: "unknown"})
	}
	if name == "testAwaitingPeriod" {
		n := int64(-12000)
		s.Facts = append(s.Facts, consult.Fact{ID: "await", Category: "更新料", Date: "2032-09-14", Yen: &n, Confidence: "unknown"})
		b, e := consult.NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			o, e := b.Snapshot().Cashflow()
			if e != nil || o.Planned.Days[len(o.Planned.Days)-1].Closing != -2700 || o.Pending == nil || o.Pending.Awaiting != 0 {
				t.Error("反映後の残高と確認待ち件数が一致しません")
			}
		})
		return b
	}
	if name == "testCashPeriods" {
		s.Facts = append(s.Facts, consult.Fact{ID: "missing-final", Category: "更新料", Date: "2032-09-14", Confidence: "unknown"})
	}
	if name == "testPendingAmountChoice" {
		s.Facts = append(s.Facts, consult.Fact{ID: "missing-amount", Category: "追加収入", Date: "2032-04-05", Confidence: "unknown"})
	}
	if name == "testMealBill" {
		today := time.Now()
		start, end := today.AddDate(0, 0, -10).Format(time.DateOnly), today.AddDate(0, 0, 12).Format(time.DateOnly)
		s = consult.Snapshot{Version: "demo", Start: start, End: end, Anchor: 15, Opening: 5000, Budgets: []consult.Budget{{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 2000}}}
		b, e := consult.NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		review, e := b.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Bills: []consult.Bill{{Card: "見本カード", Payment: end, Amount: 900, Confirmed: true}}})
		if e != nil || review.ID == "" {
			t.Fatal(e)
		}
		if _, e = b.Import(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "bill"}); e != nil {
			t.Fatal(e)
		}
		return b
	}
	if name == "testReceiptReference" || name == "testReceiptPairs" || name == "testMealTransfer" {
		today := time.Now()
		start, end := today.AddDate(0, 0, -10).Format(time.DateOnly), today.AddDate(0, 0, 12).Format(time.DateOnly)
		s = consult.Snapshot{Version: "demo", Start: start, End: end, Anchor: 15, Opening: 5000, Budgets: []consult.Budget{{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 2000}}}
		raw := "kind,source,id,date,yen,category,confidence,included\nbank,demo,fruit," + today.Format(time.DateOnly) + ",-427,見本,confirmed,false\n"
		if name == "testMealTransfer" {
			raw = "kind,source,id,date,yen,category,confidence,included\nbank,demo,cash," + start + ",-900,チャージ,confirmed,false\n"
		}
		if name == "testReceiptPairs" {
			raw += "bank,other,snack," + today.Format(time.DateOnly) + ",-427,見本,confirmed,false\n"
		}
		csv, e := s.ParseCSV(consult.CSVInput{Version: s.Version, CSV: raw})
		if e != nil || len(csv.Rows) == 0 {
			t.Fatal(e)
		}
		s.Evidence = map[string]consult.Evidence{}
		for _, line := range csv.Rows {
			row := line.Candidate
			s.Facts = append(s.Facts, row.Fact)
			s.Evidence[row.Fact.ID] = row.Evidence
		}
	}
	if name == "testPeriodChoices" {
		s.Budgets = s.Budgets[:12]
	}
	if name == "testDraftRoom" {
		s.Opening = 900000
	}
	if name == "testDraftRoom" || name == "testNewBudget" || name == "testGroupBudget" {
		s.Budgets = s.Budgets[:len(s.Budgets)-3]
	}
	if name == "testExtensionMatch" {
		s.End = "2032-04-14"
		s.Budgets = s.Budgets[:3]
		actual := int64(82300)
		s.Facts = []consult.Fact{s.Facts[0], {ID: "csv/bank", Date: "2032-04-16", Category: "給与", Yen: &actual, Confidence: "confirmed"}}
		s.Schedule.Rules = []consult.Series{{ID: "pay", Category: "給与", First: "2032-04-15", Every: 1, Yen: 81000}}
		s.Evidence = map[string]consult.Evidence{"csv/bank": {Source: "見本銀行"}}
	}
	if name == "testRollingBalance" {
		s.End = "2032-04-14"
		s.Budgets = s.Budgets[:3]
	}
	if name == "testConnectedBalance" {
		past := int64(-250)
		s.Facts = append(s.Facts, consult.Fact{ID: "past", Date: "2032-03-20", Category: "見本会費", Confidence: "confirmed", Yen: &past})
		s.Evidence = map[string]consult.Evidence{"past": {Source: "見本の請求書"}}
	}
	if name == "testRoomExclusions" {
		outflow := int64(-478)
		s.Facts = append(s.Facts,
			consult.Fact{ID: "pending-debit", Category: "見本会費", Date: "2032-03-22", Yen: &outflow, Confidence: "unknown"},
			consult.Fact{ID: "missing", Category: "見本利用料", Confidence: "unknown"})
	}
	if name == "testBalanceCandidate" {
		estimated, unknown := int64(700), int64(-400)
		s.Facts = append(s.Facts,
			consult.Fact{ID: "estimate", Date: "2032-03-27", Category: "見本手当", Confidence: "estimated", Yen: &estimated},
			consult.Fact{ID: "unverified", Date: "2032-03-27", Category: "見本費用", Confidence: "unknown", Yen: &unknown},
		)
	}
	if name == "testWeeklyFoodCoverage" {
		now := time.Now()
		monday := now.AddDate(0, 0, -(int(now.Weekday())+6)%7).Format(time.DateOnly)
		s.Food.Lots = []consult.Lot{{ID: "fruit", Bought: monday, Items: []consult.Food{{ID: "sample", Name: "見本", Unit: "個", Units: 1000}}}}
		s.Food.Meals = []consult.Meal{{ID: "skip", Date: monday, Slot: "朝", Skipped: true}, {ID: "fruit-meal", ItemID: "sample", Date: monday, Slot: "昼", Units: 1000}}
	}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	if name == "testWeeklyNavigation" {
		now := time.Now()
		monday := now.AddDate(0, 0, -7-(int(now.Weekday())+6)%7)
		for i, grams := range []int{60100, 64000} {
			date := monday.AddDate(0, 0, i).Format(time.DateOnly)
			if _, err := book.SaveDay(consult.DayChange{Date: date, Revision: i, OperationID: "fixture-" + date, Grams: grams}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if name == "testDelayIncome" {
		t.Cleanup(func() {
			saved := book.Snapshot()
			if len(saved.Facts) != len(s.Facts) {
				t.Fatal("入金の件数が変わりました")
			}
			changed := 0
			for _, f := range saved.Facts {
				if f.ID == "income1" && f.Date == "2032-04-18" && f.Confidence == "estimated" && f.Yen != nil && *f.Yen == 81000 {
					changed++
				}
			}
			if changed != 1 {
				t.Error("見込み入金の延期が未反映です")
			}
		})
	}
	if name == "testTrialOverlap" {
		t.Cleanup(func() {
			if book.Snapshot().Version != s.Version {
				t.Error("重複確認前に家計が変わりました")
			}
		})
	}
	if name == "testExpenseToFact" {
		t.Cleanup(func() {
			saved := book.Snapshot()
			if len(saved.Facts) != len(s.Facts)+1 {
				t.Error("出金件数が一致しません")
				return
			}
			f := saved.Facts[len(saved.Facts)-1]
			if f.Date != "2032-04-05" || f.Confidence != "estimated" || f.Yen == nil || *f.Yen != -30000 {
				t.Error("出金候補と登録結果が違います")
			}
		})
	}
	if name == "testTrialToIncome" || name == "testFundingToIncome" {
		day := "2032-04-12"
		if name == "testFundingToIncome" {
			day = s.Start
		}
		t.Cleanup(func() {
			saved := book.Snapshot()
			if len(saved.Facts) != len(s.Facts)+1 {
				t.Error("入金件数が一致しません")
				return
			}
			f := saved.Facts[len(saved.Facts)-1]
			if f.Category != "副業" || f.Date != day || f.Confidence != "estimated" || f.Yen == nil || *f.Yen != 3000 {
				t.Error("副業の入金候補と登録結果が違います")
			}
		})
	}
	if name == "testNextIncrease" || name == "testReuseBundle" || name == "testRecurringFollowup" || name == "testNamedStop" || name == "testCombinedStop" || name == "testStopIncome" || name == "testServiceEnd" || name == "testStopToInput" || name == "testStopRoom" {
		rule := consult.Series{ID: "existing-video", Category: "Video", Card: "見本カード", First: "2032-03-31", Every: 1, MonthsLater: 1, PaymentDay: 12, Yen: -445}
		if name == "testNextIncrease" {
			rule.ByMonth = map[time.Month]int64{time.April: -780}
		}
		rules := []consult.Series{rule}
		if name == "testCombinedStop" || name == "testStopIncome" {
			rules = append(rules, consult.Series{ID: "audio", Category: "Audio", First: "2032-03-28", Every: 1, Yen: -200})
		}
		review, err := book.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Rules: rules})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = book.Import(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "seed-video"}); err != nil {
			t.Fatal(err)
		}
		if name == "testServiceEnd" || name == "testStopToInput" {
			t.Cleanup(func() {
				s := book.Snapshot()
				if len(s.Schedule.Rules) != 1 || s.Schedule.Rules[0].ID != rule.ID || s.Schedule.Rules[0].Last != "2032-03-31" {
					t.Error("既存予定の終了日が違います")
				}
				n := 0
				for _, f := range s.Facts {
					if f.Category == "Video" {
						n++
						if f.Date != "2032-04-12" || f.Yen == nil || *f.Yen != -445 {
							t.Error("利用済みの引落が違います")
						}
					}
				}
				if n != 1 {
					t.Error("残った引落の件数が違います")
				}
			})
		}
		return book
	}
	if name == "testPostponePurchase" {
		a := consult.Bill{Card: "見本", Payment: "2032-04-18", Amount: 1000}
		z := consult.Bill{Card: "見本", Payment: "2032-05-18", Amount: 400}
		r, e := book.ReviewSchedule(consult.ScheduleInput{Version: s.Version, Bills: []consult.Bill{a, z}})
		if e != nil {
			t.Fatal(e)
		}
		v, e := book.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "seed"})
		if e != nil {
			t.Fatal(e)
		}
		p := consult.Purchase{ID: "soap", BudgetID: "home", Use: "2032-04-04", Label: "石けん", Amount: 300, PaymentID: "bill/見本/2032-04", Method: "card"}
		d, e := book.ReviewFacts(consult.Intake{Version: v.Version, Purchase: &consult.PurchaseChange{Purchase: p}})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = book.Import(consult.ConfirmImport{ID: d.ID, Version: d.Version, OperationID: "buy"}); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			last := book.Snapshot()
			if len(last.Purchases) != 1 || last.Purchases[0].PaymentID != "bill/見本/2032-05" || last.Schedule.Bills[0].Amount != 700 || last.Schedule.Bills[1].Amount != 710 {
				t.Error("支払月の変更が一致しません")
			}
		})
		return book
	}
	switch name {
	case "testScopedCardFunding", "testCardRiskFunding", "testCardRiskConsultation", "testCardRiskComparison":
	default:
		return book
	}
	rule := consult.Series{ID: "ticket", Category: "見本定期", Card: "デモ", First: "2032-03-21", Last: "2032-03-21", Every: 3, MonthsLater: 1, PaymentDay: 17, Yen: -6100}
	bill := consult.Bill{Card: "デモ", Payment: "2032-04-18", Amount: 7200, Confirmed: true}
	version := s.Version
	for _, in := range []consult.ScheduleInput{{Rules: []consult.Series{rule}}, {Bills: []consult.Bill{bill}}} {
		in.Version = version
		review, err := book.ReviewSchedule(in)
		if err != nil {
			t.Fatal(name, err)
		}
		saved, err := book.Import(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "ui-" + review.ID})
		if err != nil {
			t.Fatal(name, err)
		}
		version = saved.Version
	}
	return book
}

func TestUIBook(t *testing.T) {
	for _, name := range []string{"testScopedCardFunding", "testCardRiskFunding", "testCardRiskConsultation", "testCardRiskComparison"} {
		t.Run(name, func(t *testing.T) {
			report, err := uiBook(t, name).Snapshot().Cashflow()
			if err != nil {
				t.Fatal(err)
			}
			risk := report.CardRisk
			if risk == nil || len(risk.Charges) != 1 || risk.Amount != 6100 || risk.Charges[0].Payment != "2032-04-17" || report.PlannedFunding.Total != 9500 || risk.Planned.Total != 15600 {
				t.Fatalf("未確認の利用と別払いの比較条件に不一致 %v", risk)
			}
			standard, err := uiBook(t, "testCashflow").Snapshot().Cashflow()
			if err != nil || standard.CardRisk != nil || standard.PlannedFunding.Total != 5200 {
				t.Fatal("初期状態の分離", err, standard.PlannedFunding.Total)
			}
		})
	}
}

func TestUIBalanceReview(t *testing.T) {
	balance := int64(12345)
	for _, tc := range []struct {
		choice  string
		closing int64
	}{{"pending", -755}, {"included", 13045}} {
		book := uiBook(t, "testBalanceCandidate")
		request := consult.Rebase{
			Version: book.Snapshot().Version,
			Balance: consult.Balance{AsOf: "2032-03-27T10:20:00+09:00", Source: "銀行アプリ", Yen: &balance},
			Status:  map[string]string{"fixed": tc.choice},
		}
		review, err := book.ReviewBasis(request)
		if err != nil || len(review.Items) != 3 {
			t.Fatal("review", err)
		}
		if tc.choice == "pending" {
			book.Discard(review.ID)
			if book.Snapshot().Version != request.Version {
				t.Fatal("破棄後の版")
			}
			review, err = book.ReviewBasis(request)
			if err != nil {
				t.Fatal(err)
			}
		}
		if _, err := book.Import(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "ui-balance"}); err != nil {
			t.Fatal(err)
		}
		flow, err := book.Snapshot().Cashflow()
		if err != nil || len(flow.Required.Days) == 0 {
			t.Fatal("日別残高を取得できません", err)
		}
		if flow.Required.Days[0].Closing != tc.closing {
			t.Fatal(tc.choice, flow.Required.Days[0].Closing)
		}
	}
}
