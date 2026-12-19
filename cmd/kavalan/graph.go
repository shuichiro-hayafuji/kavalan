package main

import (
	"net/http"
	"slices"
	"sync"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	dayapi "github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
)

// graphLink は本人用サーバー単位で管理する。画面から権限や保存先を受け取らない。
type graphLink struct {
	mu      sync.RWMutex
	initial graphAccess
	build   func(graphAccess) http.Handler
	current http.Handler
}

func newGraphLink(access graphAccess) *graphLink {
	link := &graphLink{}
	link.replace(access)
	return link
}

// 処理中の登録と照合が終わってから連携を切り替える。確定履歴は同じキューに残す。
func (l *graphLink) replace(access graphAccess) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if access.graph == nil {
		access = graphAccess{}
	}
	access.scopes = slices.Clone(access.scopes)
	if l.build == nil {
		l.initial = access
		return
	}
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
	link.current = link.build(link.initial)
	link.initial = graphAccess{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		link.mu.RLock()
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
