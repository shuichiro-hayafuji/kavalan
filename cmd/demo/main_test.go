package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestDemoFlow(t *testing.T) {
	demoBudgetFollowup(t, []string{"交際費を14,800円にしたら？", "15000円"}, false)
}

func TestRetrieveFollowup(t *testing.T) {
	demoBudgetFollowup(t, []string{"食費は維持して、交際費を14800円に", "では15000円なら？"}, true)
}

func demoBudgetFollowup(t *testing.T, questions []string, restore bool) {
	h := server()
	send := func(path string, body any, result any) {
		t.Helper()
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", "http://"+addr+"/v1/"+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+addr)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), result) != nil {
			t.Fatal(w)
		}
	}
	var thread struct{ ThreadID string }
	send("threads", struct{}{}, &thread)
	var reply consult.Reply
	for i, q := range questions {
		id := ""
		if restore && i == 0 {
			id = "fixture-0000000000000001"
		}
		send("consult/chat", map[string]any{"Question": q, "ThreadID": thread.ThreadID, "Revision": i, "RequestID": id}, &reply)
		if restore && i == 0 {
			key := map[string]any{"ThreadID": thread.ThreadID, "Version": reply.Version, "Revision": reply.Revision, "RequestID": id}
			reply = consult.Reply{}
			send("consult/reply", key, &reply)
		}
		if len(reply.Proposals) != 1 || reply.Proposals[0].Result.Current.Forecast.Periods[0].MaxGap != 5200 {
			t.Fatal(reply)
		}
	}
	var a consult.Adoption
	send("confirm", consult.Choice{ThreadID: thread.ThreadID, Version: reply.Version, Revision: reply.Revision, Number: 1, OperationID: "sample"}, &a)
	if len(a.Differences) != 1 || a.Differences[0].After != 15000 || a.Current.Forecast.Days[30].Closing != 1500 {
		t.Fatal(a)
	}
}

func TestLocalOnly(t *testing.T) {
	h := server()
	for _, host := range []string{addr, "other.invalid"} {
		req := httptest.NewRequest("POST", "http://"+host+"/v1/threads", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if host != addr {
			req.Header.Set("Origin", "http://"+addr)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatal(w)
		}
	}
}

func TestSixPeriods(t *testing.T) {
	data, err := sample().Cashflow()
	if err != nil || len(data.Planned.Periods) != 6 || len(data.Planned.Days) != 184 {
		t.Fatal(err, len(data.Planned.Days))
	}
	if data.Anchor != 15 || len(data.PeriodEnds) != 6 || len(data.MonthEnds) != 6 || len(data.BeforePaydays) != 5 || data.PeriodEnds[0].Date != "2032-04-14" || data.MonthEnds[0].Date != "2032-03-31" || data.BeforePaydays[0].Payday != "2032-04-15" {
		t.Fatal(data.PeriodEnds, data.MonthEnds, data.BeforePaydays)
	}
	for i, row := range data.PeriodEnds {
		if row.Required != data.RequiredFunding.Periods[i].Closing || row.Planned != data.PlannedFunding.Periods[i].Closing {
			t.Fatal(i, row)
		}
	}
	var need int64
	for _, d := range data.Planned.Days {
		need += d.Additional
	}
	if need != 5200 || data.Planned.Periods[0].FirstGap != "2032-04-10" || data.Required.Periods[0].MaxGap != 0 {
		t.Fatal(data.Planned.Periods)
	}
	if data.Planned.Excluded["fact/pending"] != "日付未確認" {
		t.Fatal(data.Planned.Excluded)
	}
}

func TestBudgetContextAcrossPeriods(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	var thread consult.Thread
	for i, q := range []string{"食費はそのまま、4月15日からの交際費を14800円に", "15000円なら？", "食費と交際費を12000円に", "13000円", "5月の交際費を13000円に", "4月31日の交際費を13000円に", "食費は維持して15000円"} {
		r, e := thread.Discuss(t.Context(), b.Snapshot(), uint64(i), q, simulate)
		if e != nil {
			t.Fatal(e)
		}
		if i >= 2 {
			if len(r.Proposals) != 0 {
				t.Fatal("ambiguous", i)
			}
			continue
		}
		if len(r.Proposals) != 1 {
			t.Fatal(i, r.Text)
		}
		d := r.Proposals[0].Result.Differences
		if len(d) != 1 || d[0].Category != "交際費" || d[0].Start != "2032-04-15" || d[0].After != int64(14800+200*i) || !strings.Contains(r.Text, "2032-04-15") {
			t.Fatal(i, d)
		}
	}
}

func TestBudgetPreviewRespectsPeriod(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		question, start string
		gap             bool
	}{
		{"3月15日からの交際費を21000円に", "2032-03-15", true},
		{"5月15日からの交際費を14800円に", "2032-05-15", false},
		{"8月15日からの交際費を50000円に", "2032-08-15", true},
	} {
		r, e := s.Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].Start != tc.start || strings.Contains(r.Text, "マイナスになる日があります") != tc.gap {
			t.Fatal(tc, r.Text, e)
		}
	}
	for _, q := range []string{"副業はいつ必要？", "副業はいつから必要", "副業はいつまでにいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Funding) != 1 || r.Funding[0].Current.Total != 5200 || len(r.Proposals) != 0 {
			t.Fatal(q, e)
		}
	}
}

func TestMonthlyPolicy(t *testing.T) {
	s := sample()
	for i, b := range s.Budgets {
		if b.Category == "交際費" {
			s.Budgets[i].Category = "自由費"
		}
	}
	s.Budgets[5].Spent = 300
	s.Policies = map[string]string{"food": "別の費目", "social1": "旅行を優先", "social2": "別の期間"}
	book, err := consult.NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	for i, note := range []string{"余った自由費は手元に残す", "余りは貯金する", ""} {
		v := book.Snapshot().Version
		review, e := book.ReviewFacts(consult.Intake{Version: v, Policy: &consult.PolicyChange{BudgetID: "social", Text: note}})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = book.Import(consult.ConfirmImport{ID: review.ID, Version: v, OperationID: v}); e != nil {
			t.Fatal(e)
		}
		snap := book.Snapshot()
		r, e := snap.Discuss(t.Context(), "翌月の自由費はいくら使える？", simulate)
		if note == "" {
			note = "未設定"
		}
		if e != nil || len(r.Proposals) != 0 || !strings.Contains(r.Text, "予算21700円、予算残は21400円") || !strings.Contains(r.Text, "今月の方針「"+note+"」") || !strings.Contains(r.Text, "翌月の方針「旅行を優先」") || strings.Contains(r.Text, "別の") {
			t.Fatal(i, r.Text, e)
		}
		for _, q := range []string{"食費と自由費の予算は？", "翌月の交際費の方針は？", "再来月の自由費の予算は？", "今月の自由費の方針は？"} {
			r, e = snap.Discuss(t.Context(), q, simulate)
			if e != nil || strings.Contains(r.Text, "旅行を優先") || strings.Contains(r.Text, "今月の方針") != (q == "今月の自由費の方針は？") {
				t.Fatal(q, r.Text, e)
			}
		}
	}
}

func TestSourceKinds(t *testing.T) {
	s := sample()
	for q, last := range map[string]string{"翌月の交際費の予算と方針は？": "予算残と支出方針", "食費で外食に1200円使っていい？": "買い物の試算", "副業はいつまでにいくら必要？": "補填の試算"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Sources) == 0 || r.Sources[len(r.Sources)-1].Title != last {
			t.Fatal(q, r.Sources, e)
		}
	}
}

func TestPreviewWarnsAboutOtherPeriods(t *testing.T) {
	s := sample()
	r, e := s.Discuss(t.Context(), "5月15日からの交際費を14800円に", simulate)
	if e != nil || !strings.Contains(r.Text, "最初の期限は2032-04-10") || !strings.Contains(r.Text, "5200円必要") {
		t.Fatal(e, r.Text)
	}
	s.Budgets[2].Payment = "2032-09-15"
	r, e = s.Discuss(t.Context(), "3月15日からの交際費を21000円に", simulate)
	if e != nil || !strings.Contains(r.Text, "予測期間外") {
		t.Fatal(e, r.Text)
	}
}
