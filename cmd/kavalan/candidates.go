package main

import (
	"context"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	candidate "github.com/shuichiro-hayafuji/kavalan/internal/dayplan/input/httpapi"
)

// 相談に接続できても、予定とタスクの抽出に対応するとは限らない。
type candidatePlan interface {
	ownerPlan
	ExtractDay(context.Context, uint64, []string) (string, error)
	ExtractTask(context.Context, uint64, []string) (string, error)
}

// 候補の生成には台帳や外部登録の権限を渡さない。
func mountCandidates(mux *http.ServeMux, plan ownerPlan) {
	local := func(handler http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if len(r.Header.Values("X-Kavalan-Plan")) != 0 {
				w.WriteHeader(http.StatusConflict)
				return
			}
			handler(w, r)
		}
	}
	mux.HandleFunc("POST /v1/day/lines", local(candidate.Day(nil)))
	mux.HandleFunc("POST /v1/day/task-line", local(candidate.Task(nil)))
	p, ok := plan.(candidatePlan)
	if !ok {
		return
	}
	remote := func(build func(candidate.Extract) http.HandlerFunc, extract func(context.Context, uint64, []string) (string, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			choice := r.Header.Values("X-Kavalan-Plan")
			if len(choice) != 1 || choice[0] != "chatgpt" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			grant := p.Grant()
			if grant == 0 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			build(func(ctx context.Context, lines []string) (string, error) {
				if p.Grant() != grant {
					return "", consult.ErrUnauthorized
				}
				raw, err := extract(ctx, grant, lines)
				if p.Grant() != grant {
					return "", consult.ErrUnauthorized
				}
				return raw, err
			})(w, r)
		}
	}
	mux.HandleFunc("POST /v1/day/extract", remote(candidate.Day, p.ExtractDay))
	mux.HandleFunc("POST /v1/day/task-extract", remote(candidate.Task, p.ExtractTask))
}
