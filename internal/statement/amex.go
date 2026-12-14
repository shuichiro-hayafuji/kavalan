package statement

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/japanese"
)

// Invoice は会員画面と締め済み明細を照合した後の請求候補。個々の購入は出金にしない。
type Invoice struct {
	Card, Payment                 string
	Amount                        int64
	Count, Refunds, PriorPayments int
}

type screenBill struct {
	Confirmed bool
	Payment   string
	Amount    *int64
	Items     []struct {
		Kind, Use string
		Yen       int64
	}
}

const invoiceHeader = "invoice,card,payment,amount,count,refunds,prior_payments\n"

var errInvoice = errors.New("確定明細と請求情報の日付・件数・金額・入金区分を確認してください")

func (r Run) checkInvoice(v Invoice) bool {
	_, err := time.Parse(time.DateOnly, v.Payment)
	return err == nil && v.Payment >= r.From && v.Payment <= r.Through && v.Card == r.Alias && alias.MatchString(r.Alias) &&
		v.Amount >= 0 && v.Amount <= 999999999 && v.Count > 0 && v.Count <= 1000 && v.Refunds >= 0 && v.Refunds <= v.Count && v.PriorPayments >= 0 && v.PriorPayments <= v.Count-v.Refunds
}

func (v Invoice) csv(service string) string {
	return invoiceHeader + fmt.Sprintf("%s,%s,%s,%d,%d,%d,%d\n", service, v.Card, v.Payment, v.Amount, v.Count, v.Refunds, v.PriorPayments)
}

func (t Transfer) Invoice() (*Invoice, error) {
	if !strings.HasPrefix(t.CSV, invoiceHeader) {
		return nil, nil
	}
	if t.Report.Service != "amex" {
		return nil, errInvoice
	}
	fields := strings.Split(strings.TrimSuffix(strings.TrimPrefix(t.CSV, invoiceHeader), "\n"), ",")
	if len(fields) != 7 {
		return nil, errInvoice
	}
	v := Invoice{Card: fields[1], Payment: fields[2]}
	v.Amount, _ = strconv.ParseInt(fields[3], 10, 64)
	v.Count, _ = strconv.Atoi(fields[4])
	v.Refunds, _ = strconv.Atoi(fields[5])
	v.PriorPayments, _ = strconv.Atoi(fields[6])
	if !t.Report.checkInvoice(v) || v.csv(t.Report.Service) != t.CSV {
		return nil, errInvoice
	}
	return &v, nil
}

func (r Run) Amex(raw, screen []byte) (string, error) {
	var b screenBill
	d := json.NewDecoder(bytes.NewReader(screen))
	d.DisallowUnknownFields()
	if r.Service != "amex" || len(screen) > 256*1024 || len(raw) > 1024*1024 || d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !b.Confirmed || b.Amount == nil {
		return "", errInvoice
	}
	v := Invoice{Card: r.Alias, Payment: b.Payment, Amount: *b.Amount, Count: len(b.Items)}
	if !r.checkInvoice(v) {
		return "", errInvoice
	}
	// 表示順の違いを許容し、同額が複数あっても1件ずつ照合する。
	type entry struct {
		date string
		yen  int64
	}
	amounts := map[entry]int{}
	var total int64
	for _, item := range b.Items {
		if item.Yen == 0 || item.Yen > 999999999 || item.Yen < -999999999 {
			return "", errInvoice
		}
		if _, err := time.Parse(time.DateOnly, item.Use); err != nil {
			return "", errInvoice
		}
		amounts[entry{item.Use, item.Yen}]++
		switch {
		case item.Kind == "charge" && item.Yen > 0:
		case item.Kind == "refund" && item.Yen < 0:
			v.Refunds++
		case item.Kind == "prior_payment" && item.Yen < 0:
			v.PriorPayments++
			continue
		default:
			return "", errInvoice
		}
		total += item.Yen
	}
	if total != v.Amount {
		return "", errInvoice
	}
	data, err := japanese.ShiftJIS.NewDecoder().Bytes(raw)
	if err != nil || bytes.ContainsRune(data, '\uFFFD') || bytes.IndexByte(data, 0) >= 0 {
		return "", errInvoice
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 6
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, []string{"利用日", "データ処理日", "利用内容", "金額", "海外通貨利用金額", "換算レート"}) {
		return "", errInvoice
	}
	for range v.Count {
		row, err := reader.Read()
		if err != nil {
			return "", errInvoice
		}
		used, processed := statementDate(row[0]), statementDate(row[1])
		amount, err := bankYen(strings.TrimSpace(row[3]), false)
		if err != nil || amounts[entry{used, amount}] == 0 || used == "" || processed < used || processed > v.Payment {
			return "", errInvoice
		}
		amounts[entry{used, amount}]--
	}
	if _, err := reader.Read(); err != io.EOF {
		return "", errInvoice
	}
	return v.csv(r.Service), nil
}
