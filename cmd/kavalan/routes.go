package main

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	dayapi "github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
)

// mountBook は本人ログインと初期設定の後に公開する経路を限定する。
// デモや将来追加する操作を共通ハンドラーから自動で公開しない。
func mountBook(mux *http.ServeMux, app http.Handler) {
	for _, name := range []string{
		"basis", "cashflow", "facts/pending", "forecast-window", "health", "matches", "meals", "purchases", "schedule", "day",
	} {
		mux.Handle("GET /v1/"+name, app)
	}
	for _, name := range []string{
		"consult/evidence", "consult/funding", "consult/preview", "consult/query", "consult/reply", "health/estimate",
		"facts/balance-input", "facts/adjustment-input", "facts/recurring-input", "facts/monthly", "facts/monthly/card", "facts/statement", "facts/csv",
		"threads", "recheck", "recheck/expense", "corrections", "facts/rematch", "facts/monthly/review", "facts/basis", "facts/schedule", "facts/review", "facts/discard",
		"day", "confirm", "facts/confirm",
	} {
		mux.Handle("POST /v1/"+name, app)
	}
}

func records(b *consult.Book, q *msgraph.Queue, queueErr error, services connections) http.Handler {
	if q == nil && queueErr == nil {
		queueErr = msgraph.ErrJournal
	}
	plan := services.plan
	read := func() ([]dayplan.RecordedDay, error) {
		if queueErr != nil {
			return nil, queueErr
		}
		return q.RecordedDays()
	}
	plans := func(date string) (consult.ScheduleSummary, error) {
		if queueErr != nil {
			return consult.ScheduleSummary{}, queueErr
		}
		return q.ScheduleSummary(date)
	}
	mux := http.NewServeMux()
	mountCandidates(mux, plan)
	mux.HandleFunc("GET /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		onboarding.Reply(w, onboarding.Status{Ready: true, Persistent: true})
	})
	mux.HandleFunc("POST /v1/setup", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusConflict) })
	mux.HandleFunc("GET /v1/plan", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct{ Enabled, Connected bool }{plan != nil, plan != nil && plan.Grant() != 0})
	})
	mux.HandleFunc("POST /v1/facts/suggest", httpapi.Suggest(b))
	mux.HandleFunc("POST /v1/facts/lines", httpapi.Lines(b, nil))
	week := weekly.Handler(b, read)
	mux.HandleFunc("POST /v1/week/review", week)
	mux.HandleFunc("POST /v1/week/reflection", week)
	// 外部カレンダーへの接続にかかわらず、本人の選択と理由はローカルに保存する。
	choices := weekly.ChoiceHandler(b, q)
	for _, name := range []string{"categories", "choices", "propose", "choose", "rule"} {
		mux.HandleFunc("POST /v1/week/"+name, func(w http.ResponseWriter, r *http.Request) {
			if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if queueErr != nil || q == nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			choices.ServeHTTP(w, r)
		})
	}
	resolve := func(*http.Request, bool) (*consult.Book, error) { return b, nil }
	app := consult.App(resolve, nil)
	mountBook(mux, app)
	trial := dayapi.Trial(q, b.ActivityBudgets)
	mux.HandleFunc("POST /v1/day/trial", func(w http.ResponseWriter, r *http.Request) {
		if queueErr != nil || q == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		trial.ServeHTTP(w, r)
	})
	prefs := dayapi.Preferences(q)
	for _, name := range []string{"preferences", "save-preferences"} {
		mux.HandleFunc("POST /v1/day/"+name, func(w http.ResponseWriter, r *http.Request) {
			if queueErr != nil || q == nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			prefs.ServeHTTP(w, r)
		})
	}
	mux.Handle("POST /v1/day/destinations", dayapi.Destinations(services.graph, services.targets, services.scopes))
	if queueErr == nil && q != nil {
		targets := services.targets.Delegated(services.scopes)
		tasks := services.taskOptions && targets.ToDo.ID != ""
		if !tasks {
			targets.ToDo = msgraph.Destination{}
		}
		days := dayapi.Handler(b.ActivityBudgets, q, services.graph, targets, tasks)
		for _, name := range []string{"calendar-access", "preview", "categories", "compare", "confirm", "resume", "check", "missed", "history", "pending", "task", "task-options", "task-access", "task-history", "task-retry"} {
			if services.graph == nil && name != "history" && name != "missed" && name != "pending" {
				continue
			}
			mux.HandleFunc("POST /v1/day/"+name, func(w http.ResponseWriter, r *http.Request) {
				if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				switch name {
				case "task", "task-options", "task-access", "task-history", "task-retry":
					if !tasks {
						w.WriteHeader(http.StatusForbidden)
						return
					}
				case "history", "missed", "pending": // 本人の保存済み記録を扱う。
				default:
					if targets.Calendar.ID == "" {
						w.WriteHeader(http.StatusForbidden)
						return
					}
				}
				days.ServeHTTP(w, r)
			})
		}
	}
	if plan != nil {
		mux.HandleFunc("GET /v1/consult/sessions", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			grant := plan.Grant()
			if grant == 0 {
				w.WriteHeader(http.StatusConflict)
				return
			}
			cards, err := b.RecentSessions(r.Context())
			if err != nil && err != consult.ErrStale {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if plan.Grant() != grant || err == consult.ErrStale {
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(cards)
		})
		mux.HandleFunc("POST /v1/consult/chat", func(w http.ResponseWriter, r *http.Request) {
			choice := r.Header.Values("X-Kavalan-Plan")
			if len(choice) != 1 || choice[0] != "chatgpt" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			grant := plan.Grant()
			if grant == 0 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			chat := consult.AppWithRecords(resolve, func(ctx context.Context, t consult.Turn) (string, error) {
				if plan.Grant() != grant {
					return "", consult.ErrUnauthorized
				}
				answer, err := plan.Next(ctx, grant, t)
				// 最後の応答でも、認可が変わっていれば会話に保存しない。
				if plan.Grant() != grant {
					return "", consult.ErrUnauthorized
				}
				return answer, err
			}, plans, read)
			chat.ServeHTTP(w, r)
		})
	}
	return mux
}
