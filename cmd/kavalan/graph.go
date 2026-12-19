package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	dayapi "github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
)

// graphLink は本人用サーバー単位で管理する。画面から権限や保存先を受け取らない。
type graphLink struct {
	mu         sync.RWMutex
	binding    graphBinding
	generation uint64
	initial    graphAccess
	build      func(graphAccess) http.Handler
	client     *msgraph.Client
	current    http.Handler
	pending    *graphAttempt
}

// graphBinding は本人が選んだ接続先。再認可の応答で設定を上書きしない。
type graphBinding struct {
	flow        *identity.MicrosoftCode
	transport   http.RoundTripper
	subject     string
	targets     msgraph.Check
	taskOptions bool
}

func (l *graphLink) beginReconnect() uint64 {
	l.mu.Lock()
	l.install(graphAccess{})
	generation := l.generation
	l.mu.Unlock()
	return generation
}

func (l *graphLink) applyGrant(ctx context.Context, generation uint64, subject string, client *msgraph.Client, scopes []string) bool {
	l.mu.RLock()
	current := l.generation == generation && generation != 0
	l.mu.RUnlock()
	if !current {
		return false
	}
	if client == nil || strings.TrimSpace(subject) == "" || subject != l.binding.subject || ctx.Err() != nil {
		return false
	}
	scopes = slices.Clone(scopes)
	targets, ok := client.LinkedTargets(ctx, l.binding.targets, scopes)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !ok || client.Expired() || ctx.Err() != nil || l.generation != generation {
		return false
	}
	l.install(graphAccess{graph: client, targets: targets, scopes: scopes, taskOptions: l.binding.taskOptions})
	return true
}

func (l *graphLink) disconnect() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.install(graphAccess{})
}

// 処理中の登録と照合が終わってから連携を切り替える。確定履歴は同じキューに残す。
func (l *graphLink) install(access graphAccess) {
	l.pending = nil
	l.generation++
	if l.build == nil {
		l.initial = access
		return
	}
	l.client = access.graph
	l.current = l.build(access)
}

func graphRoutes(b *consult.Book, q *msgraph.Queue, link *graphLink) http.Handler {
	if link == nil {
		return graphHandler(b, q, graphAccess{})
	}
	link.mu.Lock()
	defer link.mu.Unlock()
	// 別の台帳やサーバーに同じ連携を使い回さない。
	if link.build != nil {
		return graphHandler(b, q, graphAccess{})
	}
	link.build = func(access graphAccess) http.Handler { return graphHandler(b, q, access) }
	link.client = link.initial.graph
	link.current = link.build(link.initial)
	link.initial = graphAccess{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if link.binding.flow != nil && r.URL.Path == "/v1/day/destinations" {
			w.Header().Set("X-Kavalan-Microsoft", "read")
		}
		if link.binding.flow != nil && strings.HasPrefix(r.URL.Path, "/v1/day/microsoft/") {
			link.authorize(w, r)
			return
		}
		link.mu.RLock()
		// 期限切れなら未確定の案も破棄する。ロック取得中に成立した再連携は残す。
		for link.client != nil && link.client.Expired() {
			link.mu.RUnlock()
			link.mu.Lock()
			if link.client != nil && link.client.Expired() {
				link.install(graphAccess{})
			}
			link.mu.Unlock()
			link.mu.RLock()
		}
		defer link.mu.RUnlock()
		link.current.ServeHTTP(w, r)
	})
}

func graphHandler(b *consult.Book, q *msgraph.Queue, access graphAccess) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /v1/day/destinations", dayapi.Destinations(access.graph, access.targets, access.scopes))
	if q != nil {
		targets := access.targets.Delegated(access.scopes)
		tasks := access.taskOptions && targets.ToDo.ID != ""
		if !tasks {
			targets.ToDo = msgraph.Destination{}
		}
		days := dayapi.Handler(b.ActivityBudgets, q, access.graph, targets, tasks)
		for _, name := range []string{"calendar-access", "preview", "categories", "compare", "confirm", "resume", "check", "missed", "history", "pending", "task", "task-options", "task-access", "task-history", "task-retry"} {
			if access.graph == nil && name != "history" && name != "missed" && name != "pending" {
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
	return mux
}
