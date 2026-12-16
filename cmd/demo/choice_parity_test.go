package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

// 53bfeca の翌週案、履歴、理由と判定の結果を比較する。
func TestChoiceAPIParity(t *testing.T) {
	h := sha256.New()
	for _, action := range []string{"skip", "accept", "edit"} {
		for _, keep := range []bool{false, true} {
			srv := server()
			in := choiceInput{Input: dayplan.WeekInput{Start: "2032-03-22", Title: "散歩", Minutes: 30, Free: 90, WeekendMorning: 60, Desired: 2}}
			call := func(path string) choiceView {
				raw, _ := json.Marshal(in)
				req := httptest.NewRequest("POST", "http://"+addr+"/v1/week/"+path, bytes.NewReader(raw))
				req.Header.Set("Origin", "http://"+addr)
				w := httptest.NewRecorder()
				srv.ServeHTTP(w, req)
				var out choiceView
				if w.Code == 200 {
					if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
						t.Fatal(e)
					}
				}
				copy := out
				copy.Digest = ""
				response, _ := json.Marshal(copy)
				fmt.Fprintln(h, path, w.Code, string(response), out.Digest != "")
				return out
			}
			call("categories")
			initial := call("propose")
			in.Digest = initial.Digest
			in.Revision = initial.Revision
			in.Action = action
			in.Count = map[string]int{"skip": 0, "accept": 2, "edit": 1}[action]
			in.Reason = "休日の朝は空ける"
			if keep {
				in.Rule = &dayplan.WeekRule{Reason: in.Reason, From: in.Input.Start, Limit: 2, Window: "avoid"}
			}
			call("choose")
			call("choose")
			call("choices")
			in.Input.Start = "2032-03-29"
			call("propose")
			in.Input.Cost = 1
			in.Input.Category = "未登録"
			call("propose")
			in.Input.Start = "2032-03-30"
			call("propose")
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "78d85006f0de63b5844cc41a194089f625294246a61fd60cfcac6969450bdce9" {
		t.Fatal(got)
	}
}
