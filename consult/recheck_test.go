package consult

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func changeIncome(t *testing.T, b *Book) Imported {
	t.Helper()
	s := b.Snapshot()
	row := s.Facts[1]
	row.Date = "2032-02-14"
	row.Confidence = "confirmed"
	row.Yen = yen(61)
	r, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: row, Evidence: Evidence{Source: "private-source"}, Select: true}}})
	if e != nil || r.ID == "" {
		t.Fatal(e)
	}
	v, e := b.Import(ConfirmImport{r.ID, r.Version, "other-device"})
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestRecheckAfterIncomeChange(t *testing.T) {
	b, h, c := appFixture(t)
	c.Number = 1
	v := changeIncome(t, b)
	corrected := b.Snapshot()
	old := encodeChoice(c)
	if w := request(h, "confirm", old); w.Code != 409 {
		t.Fatal(w.Code)
	}
	w := request(h, "recheck", old)
	var ref refreshedProposal
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ref) != nil || ref.ThreadID == "" || ref.Reply.Version != v.Version || len(ref.Reply.Proposals) != 1 || !ref.Reply.Rechecked || !ref.Reply.LocalPreview {
		t.Fatal(w.Code, w.Body.String())
	}
	r := ref.Reply
	if !strings.Contains(r.Text, "日付未定 salary 200円 未確認 → 2032-02-14 salary 61円 確定") || strings.Contains(w.Body.String(), "private-source") || !strings.Contains(r.Text, "必要な追加手取り　2円 → 0円") {
		t.Fatal(r.Text)
	}
	if !reflect.DeepEqual(corrected, b.Snapshot()) {
		t.Fatal("再試算で家計を変更しました")
	}
	th, e := b.thread(ref.ThreadID)
	if e != nil || strings.Contains(th.previous[0], "salary") || strings.Contains(th.previous[0], "private-source") {
		t.Fatal("再試算の履歴に明細が残りました", e)
	}
	if w := request(h, "confirm", old); w.Code != 409 {
		t.Fatal(w.Code)
	}
	c = Choice{ref.ThreadID, r.Version, "adopt-new", r.Revision, 1}
	w = request(h, "confirm", encodeChoice(c))
	if w.Code != 200 || b.Snapshot().Budgets[1].Limit != 12 || !reflect.DeepEqual(corrected.Facts, b.Snapshot().Facts) {
		t.Fatal(w.Code)
	}
	if again := request(h, "confirm", encodeChoice(c)); again.Code != 200 || again.Body.String() != w.Body.String() {
		t.Fatal(again.Code)
	}
}

func TestRecheckVersionAndPermissions(t *testing.T) {
	b, h, c := appFixture(t)
	changeIncome(t, b)
	denied := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			return nil, ErrUnauthorized
		}
		return b, nil
	}, nil)
	if w := request(denied, "recheck", encodeChoice(c)); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request(h, "recheck", strings.TrimSuffix(encodeChoice(c), "}")+`,"Limit":1}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	for _, mutate := range []func(*Choice){
		func(a *Choice) { a.Number = 3 }, func(a *Choice) { a.ThreadID = "another" }, func(a *Choice) { a.Revision++ }, func(a *Choice) { a.Version = "wrong" }, func(a *Choice) { a.OperationID = "other-device" },
	} {
		bad := c
		mutate(&bad)
		if w := request(h, "recheck", encodeChoice(bad)); w.Code != 409 {
			t.Fatal(w.Code)
		}
	}
	b.previous.expires = time.Now().Add(-time.Second)
	if w := request(h, "recheck", encodeChoice(c)); w.Code != 409 || b.previous != nil {
		t.Fatal(w.Code)
	}
}
func TestRecheckBlocksChangedBudget(t *testing.T) {
	b, h, c := appFixture(t)
	second, _ := b.StartThread()
	th, _ := b.thread(second)
	if _, e := th.Discuss(t.Context(), b.Snapshot(), 0, "別端末の相談", twoOptions); e != nil {
		t.Fatal(e)
	}
	if _, e := b.Adopt(Choice{second, c.Version, "another-choice", 1, 1}); e != nil {
		t.Fatal(e)
	}
	w := request(h, "recheck", encodeChoice(c))
	var ref refreshedProposal
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ref) != nil || ref.ThreadID != "" || len(ref.Reply.Proposals) != 0 || !strings.Contains(ref.Reply.Text, "予算の設定") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRecheckNewBudgetAfterCorrection(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 320, Facts: []Fact{{ID: "income", Category: "入金", Date: "2032-04-18", Yen: yen(130), Confidence: "estimated"}}}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "まとめて", budgetGroup)
	if e != nil || len(r.Proposals) != 1 {
		t.Fatal(e)
	}
	update := s.Facts[0]
	update.Date = "2032-05-13"
	rev, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: update, Select: true, Evidence: Evidence{Source: "入金日訂正"}}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{rev.ID, s.Version, "correction"}); e != nil {
		t.Fatal(e)
	}
	result, e := b.recheck(Choice{id, s.Version, "first", 1, 1})
	if e != nil || len(result.Reply.Proposals) != 1 || len(result.Reply.BudgetChecks) != 2 {
		t.Fatal(e)
	}
	recalculated := result.Reply.Proposals[0].Result
	if recalculated.Impact.Proposed.Total <= r.Proposals[0].Result.Impact.Proposed.Total || !reflect.DeepEqual(r.Proposals[0].Result.Differences, recalculated.Differences) {
		t.Fatal("給与日の延期による影響が不正です")
	}
	v, e := b.Adopt(Choice{result.ThreadID, result.Reply.Version, "revised", 1, 1})
	if e != nil || len(v.Differences) != 3 || !reflect.DeepEqual(v.Current.Forecast.Days, recalculated.Proposed.Forecast.Days) || !reflect.DeepEqual(b.Snapshot().Facts[0], update) {
		t.Fatal(e)
	}
}
