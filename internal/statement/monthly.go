package statement

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
)

// MonthlyCSV は照合用の個別利用だけを返す。請求確認・入出金の登録には使わない。
type MonthlyCSV struct {
	CSV                string
	Excluded, Overlaps int
}

func MonthlyCharges(service, source string, files [][]byte) (MonthlyCSV, error) {
	var result MonthlyCSV
	if !alias.MatchString(source) || len(files) == 0 || len(files) > 12 || service != "myjcb" && service != "amex" {
		return MonthlyCSV{}, errInvoice
	}
	var output bytes.Buffer
	w := csv.NewWriter(&output)
	w.Write([]string{"kind", "source", "id", "date", "merchant", "amount"})
	seen := map[string]bool{}
	total, lines := 0, 0
	for _, raw := range files {
		total += len(raw)
		if len(raw) == 0 || len(raw) > 1<<20 || total > 2<<20 {
			return MonthlyCSV{}, errInvoice
		}
		data := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
		if !utf8.Valid(data) {
			var err error
			data, err = japanese.ShiftJIS.NewDecoder().Bytes(raw)
			if err != nil {
				return MonthlyCSV{}, errInvoice
			}
		}
		if bytes.IndexByte(data, 0) >= 0 || bytes.ContainsRune(data, '\uFFFD') {
			return MonthlyCSV{}, errInvoice
		}
		occurrences := map[string]int{}
		add := func(day, processed, name string, amount int64) {
			name = strings.TrimSpace(name)
			if name == "" || day == "" || len(name) > 256 || amount <= 0 || amount > 999999999 {
				result.Excluded++
				return
			}
			base := fmt.Sprintf("%s/%s/%s/%d/%s", service, day, processed, amount, name)
			occurrences[base]++
			id := Digest(strconv.Itoa(occurrences[base]) + "/" + base)
			if seen[id] {
				result.Overlaps++
				return
			}
			seen[id] = true
			lines++
			w.Write([]string{"card", source, id, day, name, strconv.FormatInt(amount, 10)})
		}
		if service == "myjcb" {
			r := Run{Alias: source, Service: service, From: "0001-01-01", Through: "9999-12-31"}
			_, err := r.parseJCB(data, nil, func(row []string, paid int64) {
				amount, e := bankYen(strings.TrimSpace(row[4]), false)
				mode := strings.TrimSpace(row[5])
				if e != nil || amount != paid || (mode != "１回" && mode != "1回") || strings.TrimSpace(row[7]) != "" {
					result.Excluded++
					return
				}
				add(statementDate(row[2]), "", row[3], amount)
			})
			if err != nil {
				return MonthlyCSV{}, errInvoice
			}
		} else {
			rd, err := amexRows(data)
			if err != nil {
				return MonthlyCSV{}, errInvoice
			}
			for i := 0; ; i++ {
				row, e := rd.Read()
				if e == io.EOF {
					if i == 0 {
						return MonthlyCSV{}, errInvoice
					}
					break
				}
				if e != nil || i >= 1000 {
					return MonthlyCSV{}, errInvoice
				}
				day, processed := statementDate(row[0]), statementDate(row[1])
				amount, e := bankYen(strings.TrimSpace(row[3]), false)
				if day == "" || processed < day || e != nil || amount > 999999999 || amount < -999999999 {
					return MonthlyCSV{}, errInvoice
				}
				add(day, processed, row[2], amount)
			}
		}
		if lines > 1000 {
			return MonthlyCSV{}, errInvoice
		}
	}
	w.Flush()
	if w.Error() != nil || output.Len() > 256*1024 {
		return MonthlyCSV{}, errInvoice
	}
	result.CSV = output.String()
	return result, nil
}
