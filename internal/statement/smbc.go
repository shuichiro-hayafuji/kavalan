package statement

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/japanese"
)

var (
	bankColumns = []string{"年月日", "お引出し", "お預入れ", "お取り扱い内容", "残高", "メモ", "ラベル"}
	yenPattern  = regexp.MustCompile("^-?([0-9]+|[0-9]{1,3}(,[0-9]{3})+)$")
	errBank     = errors.New("三井住友銀行のCSVの列・対象期間・入出金と残高差を確認してください")
)

type movement struct {
	date, id, description string
	line                  int
	amount, balance       int64
}

// 最大千行を合計しても整数の範囲内に収める。
func bankYen(value string, optional bool) (int64, error) {
	if optional && value == "" {
		return 0, nil
	}
	if !yenPattern.MatchString(value) {
		return 0, errBank
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(value, ",", ""), 10, 54)
	if err != nil || optional && n < 0 {
		return 0, errBank
	}
	return n, nil
}

func (r Run) movement(fields []string) (movement, error) {
	date := statementDate(fields[0])
	debit, e1 := bankYen(fields[1], true)
	credit, e2 := bankYen(fields[2], true)
	balance, e3 := bankYen(fields[4], false)
	if date == "" || date < r.From || date > r.Through || e1 != nil || e2 != nil || e3 != nil || (debit == 0) == (credit == 0) {
		return movement{}, errBank
	}
	amount := credit - debit
	// メモ、ラベル、行番号、取得期間は再取得で変わり得るため識別に使わない。
	key := fmt.Sprintf("smbc/v1\x00%s\x00%d\x00%d\x00%s", date, amount, balance, fields[3])
	return movement{date: date, id: Digest(key), amount: amount, balance: balance}, nil
}

func statementDate(value string) string {
	var date string
	for _, format := range []string{"2006/1/2", "2006-1-2", "20060102", "2006年1月2日"} {
		if d, err := time.Parse(format, strings.TrimSpace(value)); err == nil {
			date = d.Format(time.DateOnly)
			break
		}
	}
	return date
}

// SMBC は公式の7列を共通CSVに変換する。元の摘要、メモ、ラベル、残高を出力しない。
func (r Run) SMBC(raw []byte) (string, error) {
	if r.Service != "smbc" || !alias.MatchString(r.Alias) || len(raw) > 1024*1024 {
		return "", errBank
	}
	data, err := japanese.ShiftJIS.NewDecoder().Bytes(raw)
	if err != nil || bytes.ContainsRune(data, '\uFFFD') || bytes.IndexByte(data, 0) >= 0 {
		return "", errBank
	}
	rows, counts, err := r.bankRows(data)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	w := csv.NewWriter(&out)
	if err := w.Write([]string{"kind", "source", "id", "date", "yen", "category", "confidence", "included"}); err != nil {
		return "", err
	}
	for _, row := range rows {
		category := "銀行入金"
		if row.amount < 0 {
			category = "銀行出金"
		}
		// 完全に一致する複数行にも行番号を振らず、本人が確認するまで保留する。
		id := row.id
		if counts[id] > 1 {
			id = ""
		}
		if err := w.Write([]string{"bank", r.Alias, id, row.date, strconv.FormatInt(row.amount, 10), category, "confirmed", "false"}); err != nil {
			return "", err
		}
	}
	w.Flush()
	if w.Error() != nil || out.Len() > 256*1024 {
		return "", errBank
	}
	return out.String(), nil
}

func (r Run) bankRows(data []byte) ([]movement, map[string]int, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = len(bankColumns)
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, bankColumns) {
		return nil, nil, errBank
	}
	var rows []movement
	counts := map[string]int{}
	ascending, descending := true, true
	for {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rows) >= 1000 {
			return nil, nil, errBank
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		row, err := r.movement(fields)
		if err != nil {
			return nil, nil, err
		}
		if len(rows) > 0 {
			prior := rows[len(rows)-1]
			ascending = ascending && prior.date <= row.date && prior.balance+row.amount == row.balance
			descending = descending && prior.date >= row.date && row.balance+prior.amount == prior.balance
			if !ascending && !descending {
				return nil, nil, errBank
			}
		}
		row.description = fields[3]
		row.line, _ = reader.FieldPos(0)
		rows = append(rows, row)
		counts[row.id]++
	}
	if len(rows) == 0 {
		return nil, nil, errBank
	}
	return rows, counts, nil
}
