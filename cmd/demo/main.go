// Command demo は架空データとルールによる応答を使うローカル専用デモ。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

const addr = "127.0.0.1:18471"

func sample() consult.Snapshot {
	const start, end = "2032-03-15", "2032-04-14"
	rent := int64(-13800)
	return consult.Snapshot{Version: "demo", Start: start, End: end, Anchor: 15, Opening: 72900,
		Facts: []consult.Fact{{ID: "fixed", Category: "固定費", Date: "2032-03-27", Yen: &rent, Confidence: "confirmed"}},
		Budgets: []consult.Budget{
			{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 34100},
			{ID: "home", Category: "日用品", Start: start, End: end, Mode: "dated", Payment: start, Limit: 8500},
			{ID: "social", Category: "交際費", Start: start, End: end, Mode: "dated", Payment: start, Limit: 21700},
		}}
}

var amount = regexp.MustCompile("[0-9]+")

func operation(key string, v any) (string, error) {
	b, err := json.Marshal(map[string]any{key: v})
	return string(b), err
}

func simulate(_ context.Context, t consult.Turn) (string, error) {
	if len(t.History) == 0 {
		return operation("Query", consult.Query{Kind: "budgets", Start: t.Start, End: t.End})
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
		msg := d.Category + "だけを変更して試算しました。"
		if report.Proposed.Forecast.Periods[0].FirstGap == "" {
			msg += "この期間に残高がマイナスになる日はありません。"
		} else {
			msg += "期間中に残高がマイナスになる日があります。"
		}
		return operation("Answer", msg)
	}
	var selected consult.Selection
	if err := json.Unmarshal([]byte(t.History[0].Result), &selected); err != nil {
		return "", err
	}
	q := strings.ReplaceAll(t.Question, ",", "")
	digits := amount.FindAllString(q, -1)
	n, err := strconv.ParseInt(amount.FindString(q), 10, 64)
	if len(digits) != 1 || err != nil || n > 9999999 || strings.ContainsAny(q, "万千百億兆.-−") || strings.Contains(q, "減ら") || strings.Contains(q, "増や") {
		return operation("Answer", "このデモでは、変更したい費目と変更後の金額を数字で入力してください。例「交際費を14800円に」")
	}
	var target string
	for _, b := range selected.Budgets {
		if strings.Contains(q, b.Category) {
			if target != "" {
				return operation("Answer", "変更したい費目を一つだけ指定してください。")
			}
			target = b.ID
		}
	}
	if target == "" && len(t.Previous) > 0 && strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(q), "円")) == digits[0] {
		var past struct{ Alternatives [][]consult.Difference }
		if json.Unmarshal([]byte(t.Previous[len(t.Previous)-1]), &past) == nil && len(past.Alternatives) == 1 && len(past.Alternatives[0]) == 1 {
			target = past.Alternatives[0][0].ID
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
	mux := http.NewServeMux()
	mux.Handle("/v1/", consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, simulate))
	for path, file := range map[string]string{"/{$}": "web/index.html", "/app-icon.svg": "web/app-icon.svg", "/app.js": "web/dist/app.js", "/app.css": "web/dist/app.css"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, file) })
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+addr) {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}
func main() {
	fmt.Printf("http://%s\n", addr)
	s := http.Server{Addr: addr, Handler: server(), ReadTimeout: 10 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(s.ListenAndServe())
}
