package consult

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestImportWithoutIncome(t *testing.T) {
	s := fundingFixture()
	s.Budgets[0].Payment = "2032-02-16"
	s.Facts[0].Yen = yen(20)
	s.Facts[1].Confidence = "estimated"
	s.Facts = append(s.Facts, Fact{ID: "fee", Category: "手数料", Date: "2032-02-16", Yen: yen(-2), Confidence: "estimated"}, Fact{ID: "bonus", Category: "賞与", Date: "2032-02-14", Yen: yen(2), Confidence: "confirmed"}, Fact{ID: "pending", Category: "未定", Date: "", Yen: yen(999), Confidence: "unknown"})
	backup := privateDir(t)
	b, e := OpenLocalBook(privateDir(t), backup, s)
	if e != nil {
		t.Fatal(e)
	}
	preview := func(version string, f Fact) Review {
		t.Helper()
		r, e := b.ReviewFacts(Intake{Version: version, Rows: []Candidate{{Fact: f, Evidence: Evidence{Source: "見本"}, Select: true}}})
		if e != nil || r.ID == "" {
			t.Fatal(e)
		}
		return r
	}
	confirmed := Fact{ID: "pay", Category: "給与", Date: "2032-02-15", Yen: yen(10), Confidence: "confirmed"}
	r := preview(s.Version, confirmed)
	check := func(v Scenario, normal, excluded Coverage, count int) {
		t.Helper()
		if v.Funding == nil || v.Funding.Coverage != normal || v.Funding.EstimatedIncomes != count || v.WithoutIncome == nil || *v.WithoutIncome != excluded {
			t.Fatal(v.Funding, v.WithoutIncome)
		}
	}
	before := Coverage{15, "2032-02-16"}
	after := Coverage{5, "2032-03-15"}
	check(r.Before, Coverage{}, before, 1)
	check(r.After, after, after, 0)
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("確認前に更新")
	}
	c := ConfirmImport{r.ID, r.Version, "confirm-pay"}
	first, e := b.Import(c)
	if e != nil || !reflect.DeepEqual(first.Current, r.After) {
		t.Fatal(e)
	}
	r = preview(first.Version, Fact{ID: "extra", Category: "報酬", Date: "2032-03-01", Yen: yen(8), Confidence: "estimated"})
	check(r.Before, after, after, 0)
	check(r.After, Coverage{}, after, 1)
	c2 := ConfirmImport{r.ID, r.Version, "new-income"}
	second, e := b.Import(c2)
	if e != nil || !reflect.DeepEqual(second.Current, r.After) {
		t.Fatal(e)
	}
	restored := openTest(t, privateDir(t), backup)
	for _, op := range []struct {
		key  ConfirmImport
		want Imported
	}{{c, first}, {c2, second}} {
		replay, e := restored.Import(op.key)
		if e != nil || !reflect.DeepEqual(replay, op.want) {
			t.Fatal("保存時点の集計", e)
		}
	}
	second.Current.WithoutIncome = nil
	data, e := json.Marshal(second)
	if e != nil {
		t.Fatal(e)
	}
	restored.imports[c2.OperationID] = importReceipt{c2, data}
	legacy, e := restored.Import(c2)
	if e != nil || legacy.Current.WithoutIncome != nil || legacy.Current.Funding.EstimatedIncomes != 1 {
		t.Fatal("旧形式", e)
	}
}
