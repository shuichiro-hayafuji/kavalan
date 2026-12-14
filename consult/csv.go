package consult

import (
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type CSVInput struct{ Version, CSV string }
type CSVReview struct {
	statementTrace
	BasisDate       string
	AsOf            string
	Version         string
	Rows            []RowReview
	Lines           []int
	Income, Expense int64
	Unknown         int
}

type CSVProblem struct {
	Line   int
	Reason string
}

func (e CSVProblem) Error() string { return fmt.Sprintf("%d行目：%s", e.Line, e.Reason) }

func sourceID(kind, source, ref string) string {
	digest := sha256.Sum256([]byte(kind + "\x00" + source + "\x00" + ref))
	return fmt.Sprintf("csv/%x", digest)
}

// ParseCSV は正規化済みの入出金を検査する。購入明細は決済と区別するため扱わない。
func (s Snapshot) ParseCSV(input CSVInput) (CSVReview, error) {
	if s.Version != input.Version {
		return CSVReview{}, ErrStale
	}
	if len(input.CSV) > 256*1024 || !utf8.ValidString(input.CSV) || strings.ContainsRune(input.CSV, 0) {
		return CSVReview{}, CSVProblem{1, "UTF-8とファイルサイズを確認してください"}
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(input.CSV, "\ufeff")))
	fields := []string{"kind", "source", "id", "date", "yen", "category", "confidence", "included"}
	r.FieldsPerRecord = len(fields)
	head, err := r.Read()
	if err != nil || !slices.Equal(head, fields) {
		return CSVReview{}, CSVProblem{1, "列名と並び順を確認してください"}
	}
	out := CSVReview{Version: s.Version, AsOf: s.AsOf, BasisDate: s.since()}
	in := Intake{Version: s.Version}
	seen := map[string]int{}
	missing := map[int]bool{}
	type payment struct {
		date   string
		amount int64
	}
	same := map[payment][]int{}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line := 1
			var parse *csv.ParseError
			if errors.As(err, &parse) {
				line = parse.Line
			}
			return CSVReview{}, CSVProblem{line, "列数か引用符を確認してください"}
		}
		line, _ := r.FieldPos(0)
		if len(in.Rows) >= 1000 {
			return CSVReview{}, CSVProblem{line, "一度に取り込めるのは1000件までです"}
		}
		for i, v := range row {
			row[i] = strings.TrimSpace(v)
		}
		kind, source, id, date, value, category, confidence, included := row[0], row[1], row[2], row[3], row[4], row[5], row[6], row[7]
		if (kind != "bank" && kind != "card_payment") || source == "" || category == "" {
			return CSVReview{}, CSVProblem{line, "入出金の種類・取得元・費目を確認してください"}
		}
		if _, err := time.Parse(time.DateOnly, date); date != "" && err != nil {
			return CSVReview{}, CSVProblem{line, "日付が不正です"}
		}
		if included != "true" && included != "false" {
			return CSVReview{}, CSVProblem{line, "残高への反映状況を確認してください"}
		}
		if confidence != "unknown" && confidence != "estimated" && confidence != "confirmed" {
			return CSVReview{}, CSVProblem{line, "確度が不正です"}
		}
		if date == "" || value == "" {
			confidence = "unknown"
		}
		if included == "true" && (confidence != "confirmed" || date > s.since() || s.AsOf == "") {
			return CSVReview{}, CSVProblem{line, "基準時点に含まれる確定取引か確認してください"}
		}
		idx := len(in.Rows)
		key := sourceID(kind, source, id)
		if id == "" {
			missing[idx] = true
			key = fmt.Sprintf("unresolved/%d", line)
		} else if previous, ok := seen[key]; ok {
			return CSVReview{}, CSVProblem{line, fmt.Sprintf("%d行目と同じ取引IDです", previous)}
		}
		seen[key] = line
		f := Fact{ID: key, Date: date, Category: category, Confidence: confidence}
		if value != "" {
			n, e := strconv.ParseInt(value, 10, 64)
			if e != nil || n == math.MinInt64 || n > 0 && kind == "card_payment" {
				return CSVReview{}, CSVProblem{line, "符号付きの円整数を確認してください"}
			}
			f.Yen = &n
			if date != "" {
				k := payment{date, n}
				same[k] = append(same[k], idx)
			}
			if n > math.MaxInt64-out.Income || n < -(math.MaxInt64-out.Expense) {
				return CSVReview{}, CSVProblem{line, "金額の合計が上限を超えました"}
			}
			if n > 0 {
				out.Income += n
			} else {
				out.Expense -= n
			}
		}
		if confidence == "unknown" {
			out.Unknown++
		}
		in.Rows = append(in.Rows, Candidate{Fact: f, Evidence: Evidence{Source: kind + "/" + source, Included: included == "true"}})
		out.Lines = append(out.Lines, line)
	}
	if len(in.Rows) == 0 {
		return CSVReview{}, CSVProblem{1, "明細がありません"}
	}
	rev, _, _, err := s.inspect(in)
	if err != nil {
		return CSVReview{}, err
	}
	out.Rows = rev.Rows
	for i := range missing {
		out.Rows[i].Status = "review"
		out.Rows[i].Candidate.Fact.ID = ""
	}
	for _, indices := range same {
		if len(indices) < 2 {
			continue
		}
		for _, i := range indices {
			row := &out.Rows[i]
			if row.Status == "registered" {
				continue
			}
			row.Status = "review"
			// 同じファイル内の候補は行番号でたどる。応答が二次的に膨らまないよう一つに絞る。
			other := indices[0]
			if i == other {
				other = indices[1]
			}
			row.Matches = append(row.Matches, fmt.Sprintf("line/%d", out.Lines[other]))
		}
	}
	return out, nil
}
