package main

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// BillingCheck --demo --risk と同じ利用と確定請求を、テスト専用の家計に順に登録する。
func uiBook(t *testing.T, name string) *consult.Book {
	t.Helper()
	s := sample()
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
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
