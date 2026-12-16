//go:build uichecks

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Webと同じAPIで先に更新し、iPhoneがメモを上書きしないことを確認する。
// 認証の署名と実際のブラウザ操作は本人用の統合試験が担当する。
func competingWeek(t *testing.T, next http.Handler) http.Handler {
	writes := 0
	var current struct {
		Date, Reflection, OperationID string
		Revision                      int
	}
	call := func(path string, data any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(data)
		if err != nil {
			t.Error(err)
		}
		req := httptest.NewRequest("POST", "http://"+addr+"/v1/week/"+path, bytes.NewReader(raw))
		req.Header.Set("Origin", "http://"+addr)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		next.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Errorf("weekly peer %s: %d", path, w.Code)
		}
		return w
	}
	t.Cleanup(func() {
		if writes != 3 {
			t.Errorf("メモの送信回数 %d", writes)
		}
		w := call("review", map[string]string{"Date": current.Date})
		var got struct {
			Reflection string
			Revision   int
		}
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Reflection != "draft" || got.Revision != current.Revision+1 {
			t.Error("別端末での記録または版が一致しません")
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/week/reflection" {
			next.ServeHTTP(w, r)
			return
		}
		writes++
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		before := current
		if json.Unmarshal(data, &current) != nil || current.Reflection != "draft" || current.OperationID == "" {
			t.Error("入力中のメモが一致しません")
		}
		switch writes {
		case 1:
			peer := current
			peer.OperationID = "web-note"
			peer.Reflection = "shared"
			call("reflection", peer)
		case 2:
			if current.Revision != before.Revision+1 || current.OperationID == before.OperationID {
				t.Error("再確認後の版と操作IDが一致しません")
			}
			saved := httptest.NewRecorder()
			next.ServeHTTP(saved, r)
			if saved.Code != 200 {
				t.Error("再確認後の保存に失敗")
			}
			// 保存後に応答だけを失った場合を再現する。
			w.WriteHeader(http.StatusBadGateway)
			return
		case 3:
			if current != before {
				t.Error("再送時にメモか操作IDが変化しました")
			}
		}
		next.ServeHTTP(w, r)
	})
}
