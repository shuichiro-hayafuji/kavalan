// Command demo は架空データを使うローカル専用デモ。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	candidate "github.com/shuichiro-hayafuji/kavalan/internal/dayplan/input/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	dayapi "github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
)

const addr = "127.0.0.1:18471"

func sample() consult.Snapshot {
	const start, end = "2032-03-15", "2032-04-14"
	rent := int64(-13800)
	s := consult.Snapshot{Version: "demo", Start: start, End: "2032-09-14", AsOf: start + "T00:00:00+09:00", BalanceSource: "デモ開始時点", Anchor: 15, Opening: 72900,
		Facts: []consult.Fact{{ID: "fixed", Category: "固定費", Date: "2032-03-27", Yen: &rent, Confidence: "confirmed"}},
		Budgets: []consult.Budget{
			{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 34100},
			{ID: "home", Category: "日用品", Start: start, End: end, Mode: "dated", Payment: start, Limit: 8500},
			{ID: "social", Category: "交際費", Start: start, End: end, Mode: "dated", Payment: start, Limit: 21700},
		}}
	first, _ := time.Parse(time.DateOnly, start)
	for month := 1; month < 6; month++ {
		d := first.AddDate(0, month, 0)
		salary := int64(81000)
		id := strconv.Itoa(month)
		s.Facts = append(s.Facts, consult.Fact{ID: "income" + id, Category: "給与", Date: d.Format(time.DateOnly), Yen: &salary, Confidence: "estimated"}, consult.Fact{ID: "fixed" + id, Category: "固定費", Date: d.AddDate(0, 0, 12).Format(time.DateOnly), Yen: &rent, Confidence: "estimated"})
		for _, budget := range s.Budgets[:3] {
			budget.ID += id
			budget.Start = d.Format(time.DateOnly)
			budget.End = d.AddDate(0, 1, -1).Format(time.DateOnly)
			if budget.Payment != "" {
				budget.Payment = budget.Start
			}
			s.Budgets = append(s.Budgets, budget)
		}
	}
	bonus := int64(6000)
	s.Facts = append(s.Facts, consult.Fact{ID: "pending", Category: "追加収入", Yen: &bonus, Confidence: "unknown"})
	return s
}

var amount = regexp.MustCompile("[0-9]+")

func operation(key string, v any) (string, error) {
	b, err := json.Marshal(map[string]any{key: v})
	return string(b), err
}

func simulate(ctx context.Context, t consult.Turn) (string, error) {
	consult.ReportChatRoute(ctx, "demo")
	raw, err := calculateDemo(t)
	return consult.LocalCalculation(ctx, raw, err)
}
func calculateDemo(t consult.Turn) (string, error) {
	if len(t.DaySkills) > 0 {
		return simulateDay(t)
	}
	t.Question = narrow(t.Question)
	if relativeYear.MatchString(t.Question) {
		return operation("Answer", errSpecifyYear.Error())
	}
	if m := expenseCompare.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return compareExpenseStep(t, m)
	}
	if m := balanceExpenseQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return balanceExpenseStep(t, m[1])
	}
	if m := ledgerQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return ledgerStep(t, m)
	}
	if m := periodCashQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return balanceStep(t, m)
	}
	if m := balanceQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return balanceStep(t, m)
	}
	for _, raw := range calendar.FindAllString(t.Question, -1) {
		if !exactDate.MatchString(raw) || consultationDate(t, raw) == "" {
			return operation("Answer", "日付と費目を確認してください。予測期間内で日付が一つに決まるよう、西暦を含む年月日で指定してください。")
		}
	}
	if rows := parseBudgetRows(t.Question); len(rows) > 0 {
		return addBudgetStep(t, rows)
	}
	if strings.Contains(t.Question, "未設定の") {
		return operation("Answer", "未設定の費目と金額を教えてください。例「未設定の食費を1日1200円で試算」")
	}
	if m := stopRequest.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return stopStep(t, m)
	}
	if m := recurringQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return recurringStep(t, m)
	}
	if m := spendingQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return spendingStep(t, m)
	}
	if m := revisePreviousCard.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return revisePreviousStep(t, m)
	}
	if m := combinedCardQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return combinedCardStep(t, m)
	}
	if m := dailyQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return roomStep(t, m)
	}
	if target, ok := dailyInput(t); ok {
		return dailyBudgetStep(t, target)
	}
	if periodMarker.MatchString(strings.TrimSpace(t.Question)) {
		return operation("Answer", "残額か期間総額と金額を確認してください。例「食費は残り30000円」")
	}
	if dailyMarker.MatchString(calendar.ReplaceAllString(t.Question, "")) {
		return operation("Answer", "日割り予算の費目と1日分の金額を指定してください。例「食費を1日1200円にしたい」")
	}
	if m := roomQuestion.FindStringSubmatch(strings.TrimSpace(t.Question)); m != nil {
		return roomStep(t, m)
	}
	if strings.Contains(t.Question, "請求") && (strings.Contains(t.Question, "前回比") || strings.Contains(t.Question, "前月比")) {
		return invoiceComparisonStep(t)
	}
	if strings.Contains(t.Question, "請求の内訳") {
		return invoiceStep(t)
	}
	if isEvidenceQuestion(t.Question) {
		return evidenceStep(t)
	}
	if strings.Contains(t.Question, "副業") {
		return fundingStep(t)
	}
	if policyQuestion(t.Question) || policyFollowup(t) != "" {
		return policyStep(t)
	}
	if followup(t.Question) {
		var last struct{ Question string }
		if len(t.Previous) == 0 || json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &last) != nil || !shoppingQuestion(last.Question) {
			return operation("Answer", "例外にする買い物の費目、使い道、金額も教えてください。")
		}
		t.Question = "今回だけ例外。" + narrow(last.Question)
	}
	if shoppingQuestion(t.Question) {
		return shoppingStep(t)
	}
	date, q, prior, ok := budgetContext(t)
	if !ok {
		return operation("Answer", "どの期間の予算ですか？ 対象の日付を一つ指定してください。例「4月15日からの交際費を15000円に」")
	}
	if len(t.History) == 0 {
		return operation("Query", consult.Query{Kind: "budget_refs", Start: date, End: date})
	}
	if len(t.History) == 2 {
		var report consult.Comparison
		if err := json.Unmarshal([]byte(t.History[1].Result), &report); err != nil {
			return "", err
		}
		if len(report.Differences) == 0 {
			return operation("Answer", "現在の予算と同じ金額です。別の金額も試せます。")
		}
		d := report.Differences[0]
		msg := d.Start + "〜" + d.End + " の" + d.Category + "だけを変更して試算しました。"
		gap := false
		for _, period := range report.Proposed.Forecast.Periods {
			if period.Start <= d.End && period.End >= d.Start && period.FirstGap != "" {
				gap = true
			}
		}
		if !gap {
			msg += "この期間に残高がマイナスになる日はありません。"
		} else {
			msg += "期間中に残高がマイナスになる日があります。"
		}
		for _, p := range report.Impact.Payments {
			if p.Outside {
				msg += "一括支払日は予測期間外のため、この変更による出金は計算に含まれません。"
			}
		}
		if plan := report.Impact.Proposed; plan.Total > 0 {
			msg += fmt.Sprintf("変更案では%sまでの全期間で追加の手取りが%d円必要です。最初の期限は%sです。", report.Impact.Through, plan.Total, plan.FirstDeadline)
		}
		return operation("Answer", msg)
	}
	var selected consult.Selection
	if err := json.Unmarshal([]byte(t.History[0].Result), &selected); err != nil {
		return "", err
	}

	digits := amount.FindAllString(q, -1)
	n, err := strconv.ParseInt(amount.FindString(q), 10, 64)
	if len(digits) != 1 || err != nil || n > 9999999 || strings.ContainsAny(q, "万千百億兆.-−") || strings.Contains(q, "減ら") || strings.Contains(q, "増や") {
		return operation("Answer", "このデモでは、変更したい費目と変更後の金額を数字で入力してください。例「交際費を14800円に」")
	}
	var target string
	for _, b := range selected.Refs {
		if strings.Contains(q, b.Category) && !protected(q, b.Category) {
			if target != "" {
				return operation("Answer", "変更したい費目を一つだけ指定してください。")
			}
			target = b.ID
		}
	}
	if target == "" && prior != "" {
		for _, b := range selected.Refs {
			if b.ID == prior {
				target = prior
			}
		}
	}
	if target == "" {
		return operation("Answer", "食費・日用品・交際費のどれを変更しますか？ 費目と金額を一緒に入力してください。")
	}
	return operation("Preview", consult.Preview{Version: t.Version, Changes: []consult.Change{{ID: target, Limit: &n}}})
}

func server() http.Handler {
	b, err := consult.NewBook(sample())
	if err != nil {
		panic(err)
	}
	return handler(b)
}
func handler(b *consult.Book) http.Handler { return localHandler(b, nil) }
func localHandler(b *consult.Book, c *plan.Connection) http.Handler {
	return localHandlerAt(b, c, addr)
}
func localHandlerAt(b *consult.Book, c *plan.Connection, addr string) http.Handler {
	return activeHandler(b, c, addr, false)
}
func activeHandler(b *consult.Book, c *plan.Connection, addr string, persistent bool) http.Handler {
	q, graph, targets := msgraph.NewDemo()
	mux := apiRoutes(b, c, persistent, q, graph, targets)
	staticFiles(mux)
	return localOnly(c.Wrap(mux), addr)
}

func apiRoutes(b *consult.Book, c *plan.Connection, persistent bool, q *msgraph.Queue, graph *msgraph.Client, targets msgraph.Check) *http.ServeMux {
	next := consult.Next(simulate)
	if c != nil {
		next = c.Next
	}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/day/destinations", dayapi.Destinations(graph, targets, []string{"Calendars.ReadWrite", "Tasks.ReadWrite"}))
	mux.Handle("POST /v1/day/trial", dayapi.Trial(q, b.ActivityBudgets))
	mux.Handle("POST /v1/day/", newDayHandler(b.ActivityBudgets, q, graph, targets))
	mux.HandleFunc("POST /v1/week/", weekly.ChoiceHandler(b, q))
	mux.HandleFunc("POST /v1/week/review", weeklyHandler(b, q))
	mux.HandleFunc("POST /v1/week/reflection", weeklyHandler(b, q))
	mux.HandleFunc("POST /v1/facts/suggest", httpapi.Suggest(b))
	mux.HandleFunc("POST /v1/day/task-line", candidate.Task(nil))
	mux.HandleFunc("POST /v1/day/lines", candidate.Day(nil))
	mux.HandleFunc("POST /v1/facts/lines", httpapi.Lines(b, nil))
	if c != nil {
		mux.HandleFunc("POST /v1/day/task-extract", candidate.Task(c.ExtractTask))
		mux.HandleFunc("POST /v1/day/extract", candidate.Day(c.ExtractDay))
		mux.HandleFunc("POST /v1/facts/extract", httpapi.Lines(b, c.Extract))
		mux.HandleFunc("POST /v1/facts/balance-extract", consult.BalanceExtraction(b, c.ExtractBalance))
		mux.HandleFunc("POST /v1/facts/recurring-extract", consult.RecurringExtraction(b, c.ExtractRecurring))
	}
	resolve := func(*http.Request, bool) (*consult.Book, error) { return b, nil }
	var app http.Handler
	if c == nil {
		app = consult.AppWithSchedule(resolve, next, q.ScheduleSummary)
	} else {
		app = consult.App(resolve, next)
	}
	// 予定作成の /v1/day/ へ日次記録の POST が転送されるのを防ぐ。
	mux.Handle("POST /v1/day", app)
	mux.Handle("/v1/", app)
	mux.HandleFunc("GET /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		setupReply(w, setupStatus{Ready: true, Persistent: persistent})
	})
	mux.HandleFunc("POST /v1/setup", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusConflict) })
	return mux
}
func staticFiles(mux *http.ServeMux) {
	for path, file := range map[string]string{"/{$}": "web/index.html", "/app-icon.svg": "web/app-icon.svg", "/app.js": "web/dist/app.js", "/app.css": "web/dist/app.css"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, file) })
	}
}
func localOnly(api http.Handler, addr string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+addr) {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		api.ServeHTTP(w, r)
	})
}
func demoMain() {
	storage := demoStorage{os.Getenv("KAVALAN_DEMO_PRIMARY"), os.Getenv("KAVALAN_DEMO_BACKUP"), os.Getenv("KAVALAN_DEMO_WITNESS")}
	mode := os.Getenv("KAVALAN_DEMO_START")
	if mode != "" && mode != "empty" {
		log.Fatal("開始方法を確認してください")
	}
	var initial *consult.Snapshot
	if mode == "" {
		s := sample()
		initial = &s
	}
	book, e := storage.open(initial)
	if e != nil {
		log.Fatal("家計の復元に失敗しました。保存先と記録を確認してください")
	}
	if storage.primary != "" {
		fmt.Println("架空データの保存を有効にしました")
	}
	var c *plan.Connection
	if os.Getenv("KAVALAN_CHATGPT") == "1" {
		home, e := os.UserConfigDir()
		if e != nil {
			log.Fatal("設定先を確認できません")
		}
		c, e = plan.Open(filepath.Join(home, "KAVALAN", "local-plan"))
		if e != nil {
			log.Fatal("ChatGPTの接続設定を確認してください")
		}
		fmt.Println("ChatGPT契約枠の接続モードです。ブラウザでサインインしてください。")
	}
	h := startHandler(book, storage, c, addr)
	fmt.Printf("http://%s\n", addr)
	s := http.Server{Addr: addr, Handler: h, ReadTimeout: 10 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(s.ListenAndServe())
}
