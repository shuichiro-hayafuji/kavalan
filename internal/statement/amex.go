package statement

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/encoding/japanese"
)

type screenBill struct {
	Confirmed bool
	Payment   string
	Amount    *int64
	Items     []struct {
		Kind, Use string
		Yen       int64
	}
}

func (r Run) Amex(raw, screen []byte) (string, error) {
	var b screenBill
	d := json.NewDecoder(bytes.NewReader(screen))
	d.DisallowUnknownFields()
	if r.Service != "amex" || len(screen) > 256*1024 || len(raw) > 1024*1024 || d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !b.Confirmed || b.Amount == nil {
		return "", errInvoice
	}
	v := Invoice{Service: r.Service, ScreenVerified: true, Card: r.Alias, Payment: b.Payment, Amount: *b.Amount, Count: len(b.Items)}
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
	reader, err := amexRows(data)
	if err != nil {
		return "", err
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

func amexRows(data []byte) (*csv.Reader, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 6
	header, err := reader.Read()
	standard := []string{"利用日", "データ処理日", "利用内容", "金額", "海外通貨利用金額", "換算レート"}
	issued := []string{"ご利用日", "データ処理日", "ご利用内容", "金額", "海外通貨利用金額", "換算レート"}
	if err != nil || (!slices.Equal(header, standard) && !slices.Equal(header, issued)) {
		return nil, errInvoice
	}
	return reader, nil
}
