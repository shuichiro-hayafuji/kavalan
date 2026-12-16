package consult

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

type balanceQuotes struct{ Date, Time, Amount, Source string }

var quotedBalanceDate = regexp.MustCompile(`^(?:(?:[0-9]{4}年)?[0-9]{1,2}月[0-9]{1,2}日|[0-9]{4}[-/][0-9]{1,2}[-/][0-9]{1,2})$`)
var quotedBalanceTime = regexp.MustCompile(`^[0-9]{1,2}(?:[:：][0-9]{2}|時[0-9]{1,2}分)$`)
var quotedBalanceAmount = regexp.MustCompile(`^[-+－＋−]?[0-9,]+円$`)
var credibleSource = regexp.MustCompile(`銀行|信金|信用金庫|通帳|明細|照会|アプリ|ネットバンク|ATM|ＡＴＭ|スクリーンショット|画面|口座`)
var uncertainBalance = regexp.MustCompile(`引き出し|引出|出し入れ|不足額|支出|引き出せる|未確認|確認前|推測|予算|前後|なら|だったら|予定|以外|外国|海外|違い|未反映|誤り|ではなく|別の口座|もう一つ|超過|以下|以上|未定|見込|予想|予測|仮定|仮に|推定|想定|たぶん|多分|およそ|約|くらい|ぐらい|程度|かも|ない|ません|なく|訂正|変更|修正|取消|合計|合算|複数|別口座|他の口座|差額|入金|出金|引落|引き落|支払|利用可能|限度額|マイナス|プラス|△|▲|午前|午後|半|正午|深夜|明日|昨日|来月|先月|来年|昨年|[?？]|[一二三四五六七八九十百千万億]+[年月日時分円]|(?i:UTC|GMT|AM|PM)`)
var otherSource = regexp.MustCompile(`銀行|信金|信用金庫|通帳|アプリ|ネットバンク|ATM|ＡＴＭ|他口座|もう一方`)
var leftoverBalanceNumber = regexp.MustCompile(`[0-9０-９円+-]|[−＋－]`)

func (s Snapshot) quotedBalance(q recurringInput, raw string) (balanceDraft, error) {
	ask := balanceDraft{Question: "確認済みの口座残高を1件だけ、日付、時刻（日本時間）、円単位の金額、取得元と一緒に入力してください。"}
	var x balanceQuotes
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > 4096 || d.Decode(&x) != nil || d.Decode(new(any)) != io.EOF {
		return ask, nil
	}
	if strings.Count(q.Text, "残高") != 1 || uncertainBalance.MatchString(q.Text) ||
		!quotedBalanceDate.MatchString(narrowNumbers(x.Date)) ||
		!quotedBalanceTime.MatchString(narrowNumbers(x.Time)) ||
		!quotedBalanceAmount.MatchString(narrowNumbers(x.Amount)) {
		return ask, nil
	}
	if !credibleSource.MatchString(x.Source) || utf8.RuneCountInString(x.Source) < 2 || utf8.RuneCountInString(x.Source) > 60 ||
		strings.ContainsAny(x.Source, "\r\n、。円") || strings.Contains(x.Source, "残高") ||
		leftoverBalanceNumber.MatchString(x.Source) {
		return ask, nil
	}
	// 引用を除いた部分に数字や符号が残れば、年や負号の欠落、別の金額などが考えられる。
	rest := q.Text
	for _, part := range []string{x.Date, x.Time, x.Amount, x.Source} {
		if strings.TrimSpace(part) != part || strings.Count(rest, part) != 1 {
			return ask, nil
		}
		rest = strings.Replace(rest, part, " ", 1)
	}
	if leftoverBalanceNumber.MatchString(rest) || otherSource.MatchString(rest) {
		return ask, nil
	}
	return s.balanceCandidate(balanceInput{q.Version, x.Date + " " + x.Time + " 残高は" + x.Amount + "、取得元：" + x.Source})
}

func BalanceExtraction(b *Book, extract func(context.Context, []string) (string, error)) http.HandlerFunc {
	return draftExtraction(b, extract, func(text string) bool { return utf8.RuneCountInString(text) <= 300 }, Snapshot.quotedBalance)
}
