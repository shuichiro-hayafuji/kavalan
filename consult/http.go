package consult

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// Load は認証済みの接続から本人を特定する。本文から本人IDを取得しない。
type Load func(*http.Request) (Snapshot, error)

var ErrUnauthorized = application.ErrUnauthorized

// Handler は照会と試算の2操作のみを公開する。
func Handler(load Load) http.Handler {
	return WithDialogue(load, nil)
}

// WithDialogue はモデル接続を設定した場合だけ会話の経路も開く。
func WithDialogue(load Load, next Next) http.Handler {
	return WithThreads(load, next, nil)
}

// ResolveThread は認証情報と会話IDから本人の相談だけを取得する。
type ResolveThread func(*http.Request, string) (*Thread, error)

func WithThreads(load Load, next Next, resolve ResolveThread) http.Handler {
	return withAgent(load, agent{model: next}, resolve)
}
func withAgent(load Load, base agent, resolve ResolveThread) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		funding := r.URL.Path == "/v1/consult/funding"
		query := r.URL.Path == "/v1/consult/query"
		chat := base.model != nil && r.URL.Path == "/v1/consult/chat"
		retrieve := resolve != nil && r.URL.Path == "/v1/consult/reply"
		if !retrieve && !funding && !chat && !query && r.URL.Path != "/v1/consult/preview" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(405)
			return
		}
		if load == nil {
			w.WriteHeader(503)
			return
		}
		s, err := load(r)
		if errors.Is(err, ErrUnauthorized) {
			w.WriteHeader(401)
			return
		}
		if err != nil || s.Version == "" {
			w.WriteHeader(503)
			return
		}
		if m, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); m != "application/json" {
			w.WriteHeader(415)
			return
		}
		if r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		dec.DisallowUnknownFields()
		var lookup replyLookup
		var message struct {
			Question, ThreadID, RequestID string
			ExpectedVersion               *string
			Revision                      uint64
		}
		// 別の収入と確認する操作は本人用の画面だけに公開する。
		var f struct {
			FundingRequest
			DistinctTrial bool
		}
		var q Query
		var p Preview
		var input any = &p
		if retrieve {
			input = &lookup
		} else if funding {
			input = &f
		} else if chat {
			input = &message
		} else if query {
			input = &q
		}
		if dec.Decode(input) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		var result any
		if retrieve {
			if lookup.ThreadID == "" || len(lookup.ThreadID) > 128 || !validRequestID.MatchString(lookup.RequestID) || lookup.Revision == 0 || lookup.Version == "" {
				w.WriteHeader(400)
				return
			}
			if lookup.Version != s.Version {
				w.WriteHeader(409)
				return
			}
			thread, e := resolve(r, lookup.ThreadID)
			if e != nil || thread == nil {
				w.WriteHeader(404)
				return
			}
			if e := thread.checkSession(r.Context(), lookup.Version, lookup.Revision); e != nil {
				if errors.Is(e, ErrStale) {
					w.WriteHeader(http.StatusConflict)
				} else {
					w.WriteHeader(http.StatusServiceUnavailable)
				}
				return
			}
			data := thread.retrieve(lookup)
			if data == nil {
				w.WriteHeader(404)
				return
			}
			result = data
		} else if chat {
			var target *Thread
			// 表示中の版は照合にだけ使い、読み込む家計の選択には使わない。
			if message.ExpectedVersion != nil && *message.ExpectedVersion != s.Version {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if message.RequestID != "" && (message.ThreadID == "" || !validRequestID.MatchString(message.RequestID)) {
				w.WriteHeader(400)
				return
			}
			if strings.TrimSpace(message.Question) == "" || len(message.Question) > 16384 {
				w.WriteHeader(400)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
			defer cancel()
			ctx = context.WithValue(ctx, chatRequestKey{}, message.RequestID)
			var reply Reply
			var disclosure ChatDisclosure
			observed := base
			observed.model = disclosure.observe(base.model)
			if message.ThreadID == "" {
				if message.Revision != 0 {
					w.WriteHeader(400)
					return
				}
				reply, err = s.answer(ctx, message.Question, observed)
			} else {
				if resolve == nil || len(message.ThreadID) > 128 {
					w.WriteHeader(400)
					return
				}
				thread, e := resolve(r, message.ThreadID)
				if e != nil || thread == nil {
					w.WriteHeader(404)
					return
				}
				target = thread
				reply, err = thread.answer(ctx, s, message.Revision, message.Question, observed)
			}
			switch {
			case errors.Is(err, ErrUnauthorized):
				w.WriteHeader(401)
				return
			case errors.Is(err, ErrQuota):
				w.WriteHeader(429)
				return
			case errors.Is(err, context.Canceled):
				return
			case errors.Is(err, context.DeadlineExceeded):
				w.WriteHeader(504)
				return
			case errors.Is(err, ErrStale):
				w.WriteHeader(409)
				return
			case err != nil:
				w.WriteHeader(502)
				return
			}
			reply.Disclosure = &disclosure
			if reply.Sources == nil {
				reply.Sources = []Source{}
			}
			if target != nil && message.RequestID != "" {
				target.rememberReply(message.RequestID, reply)
			}
			result = reply
		} else if funding {
			var simulation FundingResult
			simulation, err = s.funding(f.FundingRequest, f.DistinctTrial)
			if errors.Is(err, ErrStale) {
				w.WriteHeader(409)
				return
			}
			if err != nil {
				w.WriteHeader(422)
				return
			}
			// 本人向けの応答だけに候補を加え、モデルの照会結果には含めない。
			result = struct {
				FundingResult
				TrialIncome *TrialIncome `json:",omitempty"`
				DelayIncome *TrialIncome `json:",omitempty"`
			}{FundingResult: simulation, TrialIncome: s.trialIncome(simulation, "資金繰りで試算した副業の手取り"), DelayIncome: s.delayIncome(simulation)}
		} else if query {
			result, err = s.Select(q)
			if err != nil {
				w.WriteHeader(400)
				return
			}
		} else {
			if p.Version == "" {
				w.WriteHeader(400)
				return
			}
			if p.Version != s.Version {
				w.WriteHeader(409)
				return
			}
			result, err = s.Compare(p.Changes)
			if errors.Is(err, ErrChange) {
				w.WriteHeader(422)
				return
			}
			if err != nil {
				w.WriteHeader(503)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}
