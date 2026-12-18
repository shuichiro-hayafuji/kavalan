package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

type inspectionRow struct {
	Name, Read, Target, Permission string
}

func inspection(name, scope string, status msgraph.Inspection) inspectionRow {
	label := func(s msgraph.State, ok, denied string) string {
		switch s {
		case msgraph.Ready:
			return ok
		case msgraph.Denied:
			return denied
		case msgraph.Missing:
			return "専用リストなし"
		case msgraph.Ambiguous:
			return "同名のリストが複数あります"
		case msgraph.Mismatch:
			return "指定した保存先と異なります"
		case msgraph.SignIn:
			return "再ログインが必要です"
		case msgraph.Unchecked:
			return "未確認"
		default:
			return "確認できませんでした"
		}
	}
	return inspectionRow{name, label(status.Read, "読み取り可", "権限不足"), label(status.Target, "指定先と一致", "登録先の条件を満たしていません"), scope + "（" + label(status.Permission, "許可あり", "許可なし") + "）"}
}

// Destinations は本人が確認を求めた時だけ、接続側が持つ権限で保存先を読み取る。
func Destinations(client *msgraph.Client, expected msgraph.Check, scopes []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var in map[string]json.RawMessage
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		if r.URL.RawQuery != "" || dec.Decode(&in) != nil || in == nil || len(in) != 0 || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		calendar, todo := client.InspectDestinations(ctx, expected, scopes)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(struct {
			Configured     bool
			Calendar, ToDo inspectionRow
		}{client != nil, inspection("Outlook の既定予定表", "Calendars.ReadWrite", calendar), inspection("Microsoft To Do の KAVALAN リスト", "Tasks.ReadWrite", todo)})
	})
}
