package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 本人用APIは端末との受け渡しだけを扱い、推論先や認証情報を持たない。
type deviceExchange interface {
	ownerPlan
	Take(requestID string) (id, instruction string, turn consult.Turn)
	Reply(requestID, id, output, failure string) bool
}
type deviceTask struct {
	ID, Instruction string
	Turn            consult.Turn
}

func mountDeviceExchange(mux *http.ServeMux, resolve func(context.Context) ownerPlan) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		device, ok := resolve(r.Context()).(deviceExchange)
		if !ok {
			http.NotFound(w, r)
			return
		}
		choice := r.Header.Values("X-Kavalan-Plan")
		if len(choice) != 1 || choice[0] != "chatgpt" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if r.URL.Path == "/v1/plan/turn" {
			var input struct{ RequestID string }
			if dec.Decode(&input) != nil || input.RequestID == "" || dec.Decode(new(any)) != io.EOF {
				w.WriteHeader(400)
				return
			}
			var task deviceTask
			task.ID, task.Instruction, task.Turn = device.Take(input.RequestID)
			if task.ID == "" {
				w.WriteHeader(204)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(task)
			return
		}
		var result struct{ RequestID, ID, Output, Failure string }
		if dec.Decode(&result) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		if !device.Reply(result.RequestID, result.ID, result.Output, result.Failure) {
			w.WriteHeader(409)
			return
		}
		w.WriteHeader(204)
	}
	mux.HandleFunc("POST /v1/plan/turn", handle)
	mux.HandleFunc("POST /v1/plan/reply", handle)
}
