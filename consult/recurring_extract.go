package consult

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type recurringQuotes struct {
	Category, Day, Normal, Special, Direction, Increase string
	Months                                              []string
}

var recurringUnits = regexp.MustCompile(`[0-9０-９][0-9０-９,，]*[日月円]?`)
var recurringDirection = regexp.MustCompile(`引き落とし|引落し|引落|引き落とされ|支払い|支払う|支払って|払う|払って|出金|入金|振り込まれ|受け取る`)
var monthListSeparator = regexp.MustCompile(`^[ 　]*(?:、|・|と|及び|および|,|，|/|／)[ 　]*$`)
var recurringIncrease = regexp.MustCompile(`増額|増し|追加`)
var unsupportedRecurring = regexp.MustCompile(`カード|隔月|翌月|来月|今月|先月|今後は|まで|から開始|終了|解約|停止|取消|変更|訂正|休止|除く|以外|なし|ない|ません|未定|未確認|かも|くらい|程度|[?？+-]|減額|割引|差額|増える|増や|上乗せ|多く|プラス|数か月|年に|今年|来年|前年|今度|からは|臨時|予定外|中止|キャンセル|ではなく|[−＋－]|[一二三四五六七八九十百千万億]+[月日円]`)

// 金額・日付の部分一致や、通常額と特別額の入れ替えを防ぐ。
// 通常額の後に指定月、指定月の後に特別額が並ぶ説明だけを扱う。
func (s Snapshot) quotedRecurring(q recurringInput, raw string) (recurringDraft, error) {
	if halfYearMention.MatchString(q.Text) || serviceEndIntent.MatchString(q.Text) || HasPayLabel(q.Text) || strings.Contains(q.Text, "最終入金日") {
		return s.recurring(q)
	}
	ask := recurringDraft{Question: "毎月の日付、費目、支払いか入金か、通常額を明記してください。指定月とその金額は通常額の後に続け、差額なら「増額」と書いてください。"}
	if strings.Contains(q.Text, "翌月") || strings.Contains(q.Text, "カード") {
		if q.Version != s.Version {
			return recurringDraft{}, ErrStale
		}
		var quoted cycleQuotes
		d := json.NewDecoder(strings.NewReader(raw))
		d.DisallowUnknownFields()
		expected, ok := cycleFields(q.Text)
		if !ok || len(raw) > 4096 || d.Decode(&quoted) != nil || d.Decode(new(any)) != io.EOF {
			return cycleQuestion(), nil
		}
		for _, v := range []string{quoted.Category, quoted.First, quoted.Every, quoted.Normal, quoted.Card, quoted.Payment} {
			if !strings.Contains(q.Text, v) {
				return cycleQuestion(), nil
			}
		}
		if (cycleQuotes{quoted.Category, narrowNumbers(quoted.First), narrowNumbers(quoted.Every), narrowNumbers(quoted.Normal), narrowNumbers(quoted.Card), narrowNumbers(quoted.Payment)}) != expected {
			return cycleQuestion(), nil
		}
		return s.cycleDraft(expected), nil
	}
	var x recurringQuotes
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > 4096 || d.Decode(&x) != nil || d.Decode(new(any)) != io.EOF || x.Category == "" || len(x.Months) > 12 || !strings.Contains(q.Text, x.Category) {
		return ask, nil
	}
	name, line, explicit := monthlyParts(q.Text)
	if explicit && name != x.Category || !validMonthlyName(x.Category) {
		return ask, nil
	}
	if strings.Count(line, "毎月") != 1 || unsupportedRecurring.MatchString(line) {
		return ask, nil
	}
	dir := recurringDirection.FindAllString(line, -1)
	if len(dir) != 1 || dir[0] != x.Direction {
		return ask, nil
	}
	action := "支払い"
	switch x.Direction {
	case "入金", "振り込まれ", "受け取る":
		action = "入金"
	}
	parts := recurringUnits.FindAllString(line, -1)
	if !strings.HasSuffix(x.Day, "日") || !strings.HasSuffix(x.Normal, "円") || len(parts) < 2 {
		return ask, nil
	}
	if parts[0] == x.Normal {
		parts[0], parts[1] = parts[1], parts[0]
	}
	expected := []string{x.Day, x.Normal}
	inc := recurringIncrease.FindAllString(line, -1)
	suffix := ""
	if len(x.Months) > 0 {
		if !strings.HasSuffix(x.Special, "円") {
			return ask, nil
		}
		positions := recurringUnits.FindAllStringIndex(line, -1)
		if len(positions) != len(x.Months)+3 {
			return ask, nil
		}
		for i, m := range x.Months {
			if i > 0 && !monthListSeparator.MatchString(line[positions[i+1][1]:positions[i+2][0]]) {
				return ask, nil
			}
			if !strings.HasSuffix(m, "月") {
				return ask, nil
			}
		}
		expected = append(expected, x.Months...)
		expected = append(expected, x.Special)
		if len(inc) > 0 {
			after := line[positions[len(positions)-1][1]:]
			if len(inc) != 1 || x.Increase != inc[0] || !strings.HasPrefix(after, x.Increase) {
				return ask, nil
			}
		}
		suffix = "、" + strings.Join(x.Months, "と") + "は" + x.Special + x.Increase
	} else if x.Special != "" || x.Increase != "" || len(inc) != 0 {
		return ask, nil
	}
	if len(inc) == 0 && x.Increase != "" || len(parts) != len(expected) {
		return ask, nil
	}
	for i, token := range expected {
		if parts[i] != token {
			return ask, nil
		}
	}
	return s.recurring(recurringInput{q.Version, x.Category + "は毎月" + x.Day + "に" + x.Normal + "を" + action + suffix})
}

// RecurringExtraction は入力文だけを外部へ渡し、保存用の操作IDは発行しない。
func RecurringExtraction(b *Book, extract func(context.Context, []string) (string, error)) http.HandlerFunc {
	return draftExtraction(b, extract, func(text string) bool { return len(text) <= 1024 && !strings.ContainsAny(text, "\r\n") }, Snapshot.quotedRecurring)
}

// 送信前の入力検証と、応答を受け取った後の版確認を共通化する。
func draftExtraction[T any](b *Book, extract func(context.Context, []string) (string, error), valid func(string) bool, parse func(Snapshot, recurringInput, string) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			w.WriteHeader(415)
			return
		}
		var q recurringInput
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if r.URL.RawQuery != "" || d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		if strings.TrimSpace(q.Text) == "" || !valid(q.Text) {
			w.WriteHeader(422)
			return
		}
		s := b.Snapshot()
		if s.Version != q.Version {
			w.WriteHeader(409)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		raw, err := extract(ctx, []string{q.Text})
		switch {
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(401)
			return
		case errors.Is(err, ErrQuota):
			w.WriteHeader(429)
			return
		case err != nil || ctx.Err() != nil:
			w.WriteHeader(502)
			return
		}
		if b.Snapshot().Version != q.Version {
			w.WriteHeader(409)
			return
		}
		c, err := parse(s, q, raw)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c)
	}
}
