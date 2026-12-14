package main

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

type explanation struct{ Text, Target, Version string }

var add = regexp.MustCompile(`^(?:([0-9]{1,2})月([0-9]{1,2})日[にの]?)?([ぁ-んァ-ヶ一-龠ー]{1,24}?)(?:を|が|で)?([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)円(?:の|を)?(入金|出金|支払い|支払う|入る|引き落とし)(?:予定|する)?[。？]?$`)
var confirmEstimate = regexp.MustCompile(`^([0-9]{1,2})月([0-9]{1,2})日の([ぁ-んァ-ヶ一-龠ー]{1,24}?)(?:を|は|が)(?:([0-9]{1,2})月([0-9]{1,2})日に)?(?:([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)円(入金|出金|支払い|引き落とし)で)?確定(?:した|する)?[。]?$`)
var nextMonth = regexp.MustCompile(`^([0-9]{1,2})月([0-9]{1,2})日の([ぁ-んァ-ヶ一-龠ー]{1,24}?)(?:の引き落とし|の引落)?を翌月(?:([0-9]{1,2})日)?に(?:変更|移動|延期|ずらす|して)(?:する)?[。？]?$`)
var move = regexp.MustCompile(`^(?:([0-9]{1,2})月([0-9]{1,2})日の)?([ぁ-んァ-ヶ一-龠ー]{1,24}?)を([0-9]{1,2})月([0-9]{1,2})日に(?:変更|移動|延期|ずらす|して)(?:する)?[。？]?$`)

func monthDay(month, day string) string {
	if month == "" {
		return ""
	}
	m, _ := strconv.Atoi(month)
	d, _ := strconv.Atoi(day)
	return fmt.Sprintf("2032-%02d-%02d", m, d)
}
func parse(text string) (consult.FactIntent, error) {
	text = narrow(strings.Join(strings.Fields(text), ""))
	if strings.Contains(text, "確定") {
		v := confirmEstimate.FindStringSubmatch(text)
		if v == nil {
			return consult.FactIntent{}, consult.ErrCandidate
		}
		intent := consult.FactIntent{Category: v[3], OriginalDate: monthDay(v[1], v[2]), Date: monthDay(v[4], v[5]), Update: true, Confirm: true}
		if v[6] != "" {
			n, e := strconv.ParseInt(strings.ReplaceAll(v[6], ",", ""), 10, 64)
			if e != nil || n < 1 || n > 999999999 {
				return consult.FactIntent{}, consult.ErrCandidate
			}
			if v[7] != "入金" {
				n = -n
			}
			intent.Yen = &n
		}
		return intent, nil
	}
	if v := nextMonth.FindStringSubmatch(text); v != nil {
		original := monthDay(v[1], v[2])
		t, e := time.Parse(time.DateOnly, original)
		if e != nil {
			return consult.FactIntent{}, consult.ErrCandidate
		}
		d := t.Day()
		if v[4] != "" {
			d, _ = strconv.Atoi(v[4])
		}
		next := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		if d < 1 || d > next.AddDate(0, 1, -1).Day() {
			return consult.FactIntent{}, consult.ErrCandidate
		}
		return consult.FactIntent{Category: v[3], OriginalDate: original, Date: next.AddDate(0, 0, d-1).Format(time.DateOnly), Update: true}, nil
	}
	if v := move.FindStringSubmatch(text); v != nil {
		return consult.FactIntent{Category: v[3], OriginalDate: monthDay(v[1], v[2]), Date: monthDay(v[4], v[5]), Update: true}, nil
	}
	match := add.FindStringSubmatch(text)
	if match == nil {
		return consult.FactIntent{}, consult.ErrCandidate
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(match[4], ",", ""), 10, 64)
	if err != nil || n < 1 || n > 999999999 {
		return consult.FactIntent{}, consult.ErrCandidate
	}
	if match[5] != "入金" && match[5] != "入る" {
		n = -n
	}
	return consult.FactIntent{Category: match[3], Date: monthDay(match[1], match[2]), Yen: &n}, nil
}

func suggest(b *consult.Book) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var in explanation
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		s := b.Snapshot()
		if (in.Target != "" || in.Version != "") && in.Version != s.Version {
			w.WriteHeader(409)
			return
		}
		intent, err := parse(in.Text)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		out, err := s.Suggest(intent, in.Target)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}
