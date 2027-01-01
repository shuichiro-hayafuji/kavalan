package consult

import (
	"reflect"
	"testing"
)

// 25A・26A。基準日から見た不足額と、後で補った明細の履歴を分ける。
func TestInitialScopeAndFunding(t *testing.T) {
	b, err := NewBook(Snapshot{Version: "v", Start: "2032-04-14", End: "2032-04-16", Anchor: 15, Opening: 100, AsOf: "2032-04-14T09:00:00+09:00", BalanceSource: "見本"})
	if err != nil {
		t.Fatal(err)
	}
	const current = "bank,alpha,posted,2032-04-14,-90,反映済み,confirmed,true\n" +
		"bank,alpha,due,2032-04-14,-130,未決済,confirmed,false\n" +
		"bank,alpha,pay,2032-04-15,120,給与,confirmed,false\n" +
		"bank,alpha,bill,2032-04-15,-100,引落,confirmed,false\n" +
		"bank,alpha,fee,2032-04-16,-40,会費,confirmed,false\n"
	add := func(key, rows string, expected int) {
		t.Helper()
		s := b.Snapshot()
		parsed, e := s.ParseCSV(CSVInput{s.Version, header + rows})
		if e != nil {
			t.Fatal(e)
		}
		input := Intake{Version: s.Version}
		for _, r := range parsed.Rows {
			if r.Status == "registered" {
				continue
			}
			c := r.Candidate
			c.Select = true
			if c.Fact.Date == s.Start {
				c.BasisChoice = "pending"
				if c.Fact.Category == "反映済み" {
					c.BasisChoice = "included"
				}
			}
			input.Rows = append(input.Rows, c)
		}
		if len(input.Rows) != expected {
			t.Fatal("新規件数", len(input.Rows))
		}
		review, e := b.ReviewFacts(input)
		if e != nil || review.ID == "" || !reflect.DeepEqual(b.Snapshot(), s) {
			t.Fatal("確認", e)
		}
		cmd := ConfirmImport{review.ID, review.Version, key}
		for range 2 {
			saved, e := b.Import(cmd)
			if e != nil || saved.Count != expected {
				t.Fatal("再送", e)
			}
		}
	}
	add("initial", current, 5)
	before, e := b.Snapshot().Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	days := before.Required.Days
	if len(days) != 3 || days[0].Additional != 30 || days[1].DebitFirstGap != 130 || days[1].Closing != -10 || days[1].Additional != 0 || days[2].Additional != 20 || days[2].Cumulative != 50 || days[2].Closing != -50 {
		t.Fatal(days)
	}
	add("earlier", "bank,alpha,prior,2032-03-31,-200,過去,confirmed,true\n"+current, 1)
	after, e := b.Snapshot().Cashflow()
	if e != nil || len(b.Snapshot().Facts) != 6 || !reflect.DeepEqual(before.Required.Days, after.Required.Days) || !reflect.DeepEqual(before.Required.Periods, after.Required.Periods) {
		t.Fatal("過去分の追加", e)
	}
}
