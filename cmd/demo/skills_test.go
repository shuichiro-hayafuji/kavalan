package main

import (
	"encoding/json"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDailyAgent(t *testing.T) {
	h := server()
	req := httptest.NewRequest("POST", "http://"+addr+"/v1/consult/chat", strings.NewReader(`{"Question":"2032-03-15の食事と体重と予定を教えて"}`))
	req.Header.Set("Origin", "http://"+addr)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var reply consult.Reply
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.Sources) != 3 || reply.Disclosure == nil || reply.Disclosure.Route != "demo" {
		t.Fatal(w.Code, w.Body.String())
	}
	for i, title := range []string{"食事", "体重", "予定"} {
		if reply.Sources[i].Title != title || !strings.Contains(reply.Text, reply.Sources[i].Detail) {
			t.Fatal(title)
		}
	}
}
