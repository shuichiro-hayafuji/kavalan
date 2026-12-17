package consult

import (
	"reflect"
	"testing"
)

func TestMonthlyBankReview(t *testing.T) {
	s := fixture()
	s.AsOf = s.Start + "T00:00:00+09:00"
	s.BalanceSource = "見本"
	s.Evidence = map[string]Evidence{}
	for _, day := range []string{"2031-12-14", "2032-01-14"} {
		id := sourceID("bank", "main", day)
		s.Evidence[id] = Evidence{Source: "bank/main", Included: true}
		s.Facts = append(s.Facts, Fact{ID: id, Category: "銀行出金", Date: day, Yen: yen(-8), Confidence: "confirmed"})
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	old := b.Snapshot()
	raw := []byte("年月日,お引出し,お預入れ,お取り扱い内容,残高,メモ,ラベル\n2031/12/14,8,,会費,92,,\n2031/12/15,12,,カード代金,80,,\n2032/1/14,8,,会費,72,,\n2032/1/15,12,,カード代金,60,,\n")
	out, e := old.monthlyCard(monthlyCardInput{s.Version, "smbc", "main", [][]byte{raw, raw}})
	if e != nil || out.Overlaps != 2 || out.Excluded != 4 || len(out.Report.Candidates) != 1 || out.Report.Inspected != 2 {
		t.Fatal(e, out)
	}
	c := out.Report.Candidates[0]
	if c.Kind != "bank" || c.Merchant != "会費" || len(c.History[0].Origins) != 2 || c.First != "2032-02-14" {
		t.Fatal(c)
	}
	req := MonthlyReview{MonthlyInput: MonthlyInput{s.Version, out.CSV}, Choices: []MonthlyChoice{{Key: c.Key, Choice: "continue", First: c.First, Amount: 8, Category: c.Merchant}}}
	if _, e = b.ReviewMonthly(req); e == nil {
		t.Fatal("カード代金との区別が未確認")
	}
	req.Choices[0].Distinct = true
	review, e := b.ReviewMonthly(req)
	if e != nil || len(review.Schedule.Lines) != 1 || review.After.Forecast.Days[1].Closing != review.Before.Forecast.Days[1].Closing-8 || !reflect.DeepEqual(old, b.Snapshot()) {
		t.Fatal(e, review.Schedule)
	}
}
