package consult

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type balanceInput struct{ Version, Text string }
type balanceDraft struct {
	Candidate *Balance
	Question  string
}

// 日時は日本時間の分単位。原文にない現在時刻や、複数の残高の合計を作らない。
var balanceSource = regexp.MustCompile(`(?:、|\r?\n)(?:取得元|根拠) *[：:] *([^、\r\n]+)$`)
var balanceDate = regexp.MustCompile(`^(?:([0-9]{4})年)?([0-9]{1,2})月([0-9]{1,2})日 *`)
var balanceISO = regexp.MustCompile(`^([0-9]{4})([-/])([0-9]{1,2})([-/])([0-9]{1,2})(?: +|T)`)
var balanceClock = regexp.MustCompile(`^([0-9]{1,2})(?::([0-9]{2})|時([0-9]{1,2})分) *(?:時点)?(?:の|、| )*`)
var balanceValue = regexp.MustCompile(`^(?:口座|預金|基準)?残高 *(?:は|:)? *([+-]?(?:0|[1-9][0-9]{0,11}|[1-9][0-9]{0,2}(?:,[0-9]{3}){1,3})) *円(?:です)?。?$`)

func (s Snapshot) balanceCandidate(q balanceInput) (balanceDraft, error) {
	if q.Version != s.Version {
		return balanceDraft{}, ErrStale
	}
	raw := strings.TrimSpace(q.Text)
	if raw == "" || utf8.RuneCountInString(raw) > 300 {
		return balanceDraft{}, ErrCandidate
	}
	ask := func(msg string) (balanceDraft, error) { return balanceDraft{Question: msg}, nil }
	source := ""
	if m := balanceSource.FindStringSubmatch(raw); m != nil {
		source = strings.TrimSpace(m[1])
		if source == "" || strings.Contains(source, "円") || utf8.RuneCountInString(source) > 60 {
			return ask("取得元には資料名を1つだけ入力してください。")
		}
		raw = strings.TrimSuffix(raw, m[0])
	}
	line := strings.NewReplacer("：", ":", "－", "-", "−", "-", "＋", "+", "／", "/", "　", " ").Replace(narrowNumbers(raw))
	var year, month, day string
	if m := balanceDate.FindStringSubmatch(line); m != nil {
		year, month, day = m[1], m[2], m[3]
		line = line[len(m[0]):]
	} else if m := balanceISO.FindStringSubmatch(line); m != nil && m[2] == m[4] {
		year, month, day = m[1], m[3], m[5]
		line = line[len(m[0]):]
	} else {
		return ask("残高を確認した日付から入力してください。")
	}
	clock := balanceClock.FindStringSubmatch(line)
	if clock == nil {
		return ask("残高を確認した時刻を日本時間の24時間表記で入力してください。")
	}
	value := balanceValue.FindStringSubmatch(line[len(clock[0]):])
	if value == nil {
		return ask("確認した残高を「残高は12,345円」のように1件だけ入力してください。")
	}
	amount, err := strconv.ParseInt(strings.ReplaceAll(value[1], ",", ""), 10, 64)
	if err != nil {
		return balanceDraft{}, ErrCandidate
	}
	first, e1 := time.Parse(time.DateOnly, s.since())
	last, e2 := time.Parse(time.DateOnly, s.End)
	if e1 != nil || e2 != nil {
		return balanceDraft{}, ErrCandidate
	}
	stamp := ""
	for y := first.Year(); y <= last.Year(); y++ {
		if year != "" && year != fmt.Sprintf("%04d", y) {
			continue
		}
		date := fmt.Sprintf("%04d-%02s-%02s", y, month, day)
		if date < s.since() || date > s.End {
			continue
		}
		candidate := fmt.Sprintf("%sT%02s:%02s:00+09:00", date, clock[1], clock[2]+clock[3])
		if _, err := time.Parse(time.RFC3339, candidate); err != nil {
			continue
		}
		if stamp != "" {
			return ask("対象の年が複数あります。西暦を入力してください。")
		}
		stamp = candidate
	}
	if stamp == "" {
		return ask("予測期間内の実在する日時を入力してください。")
	}
	if source == "" {
		return ask("末尾に「、取得元：銀行アプリ」のように残高を確認した資料名を付けてください。")
	}
	return balanceDraft{Candidate: &Balance{AsOf: stamp, Yen: &amount, Source: source}}, nil
}
