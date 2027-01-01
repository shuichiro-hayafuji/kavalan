package statement

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/japanese"
)

const jcbHeader = "invoice,card,payment,amount,count,refunds,missing_use,missing_amount,verified,skip_count,skip_yen,changed\n"

var jcbPendingHeader = strings.TrimSuffix(jcbHeader, "\n") + ",pending_payment\n"

func (t Transfer) jcbInvoice() (*Invoice, error) {
	header, columns := jcbHeader, 12
	if strings.HasPrefix(t.CSV, jcbPendingHeader) {
		header, columns = jcbPendingHeader, 13
	}
	fields := strings.Split(strings.TrimSuffix(strings.TrimPrefix(t.CSV, header), "\n"), ",")
	if len(fields) != columns || t.Report.Service != "myjcb" {
		return nil, errInvoice
	}
	v := Invoice{Service: fields[0], Card: fields[1], Payment: fields[2]}
	v.Amount, _ = strconv.ParseInt(fields[3], 10, 64)
	v.Count, _ = strconv.Atoi(fields[4])
	v.Refunds, _ = strconv.Atoi(fields[5])
	v.MissingUse, _ = strconv.Atoi(fields[6])
	v.MissingAmount, _ = strconv.Atoi(fields[7])
	v.ScreenVerified, _ = strconv.ParseBool(fields[8])
	v.SkipCount, _ = strconv.Atoi(fields[9])
	v.SkipYen, _ = strconv.ParseInt(fields[10], 10, 64)
	v.Changed, _ = strconv.Atoi(fields[11])
	if columns == 13 {
		v.PendingPayment, _ = strconv.Atoi(fields[12])
	}
	if !t.Report.checkInvoice(v) || v.Changed < 0 || v.Changed > 1000-v.Count || v.PendingPayment < 0 || v.PendingPayment > 1000-v.Count-v.Changed || v.csv(t.Report.Service) != t.CSV || v.MissingUse < 0 || v.MissingUse > v.Count || v.MissingAmount < 0 || v.MissingAmount > v.Count || v.SkipCount < 0 || v.SkipCount > v.Count-v.Refunds || v.SkipYen < 0 || v.SkipYen > int64(v.SkipCount)*999999999 || !v.ScreenVerified && v.SkipCount != 0 {
		return nil, errInvoice
	}
	return &v, nil
}

// MyJCB の会員画面で表示した今回支払額を1件ずつ照合する。利用額から支払額を補完しない。
func (v *Invoice) verifyJCB(screen []byte, amounts map[int64]int) error {
	var proof struct {
		Confirmed bool
		Payment   string
		Amount    *int64
		Items     []struct {
			Yen  *int64
			Kind string
		}
	}
	d := json.NewDecoder(bytes.NewReader(screen))
	d.DisallowUnknownFields()
	if len(screen) > 256*1024 || d.Decode(&proof) != nil || d.Decode(new(any)) != io.EOF || !proof.Confirmed || proof.Payment != v.Payment || proof.Amount == nil || *proof.Amount != v.Amount || len(proof.Items) != v.Count {
		return errInvoice
	}
	for _, item := range proof.Items {
		if item.Yen == nil || amounts[*item.Yen] == 0 {
			return errInvoice
		}
		amounts[*item.Yen]--
		switch item.Kind {
		case "skip":
			if *item.Yen < 0 {
				return errInvoice
			}
			v.SkipCount++
			v.SkipYen += *item.Yen
		case "payment":
			if *item.Yen < 0 {
				return errInvoice
			}
		case "refund":
			if *item.Yen >= 0 {
				return errInvoice
			}
		default:
			return errInvoice
		}
	}
	v.ScreenVerified = true
	return nil
}

func (r Run) MyJCB(raw, screen []byte) (string, error) {
	if r.Service != "myjcb" || len(raw) > 1024*1024 {
		return "", errInvoice
	}
	data, err := japanese.ShiftJIS.NewDecoder().Bytes(raw)
	if err != nil || bytes.ContainsRune(data, '\uFFFD') || bytes.IndexByte(data, 0) >= 0 {
		return "", errInvoice
	}
	return r.parseJCB(data, screen, nil)
}

func (r Run) parseJCB(data, screen []byte, collect func([]string, int64, int)) (string, error) {
	rd := csv.NewReader(bytes.NewReader(data))
	rd.FieldsPerRecord = 4
	var v Invoice
	v.Service, v.Card = r.Service, r.Alias
	for i := range 4 {
		fields, err := rd.Read()
		if err != nil {
			return "", errInvoice
		}
		label, value := strings.TrimSpace(fields[2]), strings.TrimSpace(fields[3])
		if i == 0 {
			if label != "今回のお支払日" {
				return "", errInvoice
			}
			v.Payment = statementDate(value)
		} else if i == 1 {
			if label != "今回のお支払金額合計(￥)" {
				return "", errInvoice
			}
			v.Amount, err = bankYen(value, false)
			if err != nil {
				return "", errInvoice
			}
		} else if !strings.Contains(label, "合計") {
			return "", errInvoice
		}
	}
	// 口座等の識別情報を含み得る行は読み飛ばし、出力しない。
	rd.FieldsPerRecord = 1
	if _, err := rd.Read(); err != nil {
		return "", errInvoice
	}
	rd.FieldsPerRecord = 12
	header, err := rd.Read()
	if err != nil || !slices.Equal(header, []string{"ご利用者", "カテゴリ", "ご利用日", "ご利用先など", "ご利用金額(￥)", "支払区分", "今回回数", "訂正サイン", "お支払い金額(￥)", "国内／海外", "摘要", "備考"}) {
		return "", errInvoice
	}
	amounts := map[int64]int{}
	var total int64
	for {
		row, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil || v.Count+v.Changed+v.PendingPayment >= 1000 {
			return "", errInvoice
		}
		if strings.TrimSpace(row[8]) == "" && strings.TrimSpace(row[7]) == "支払方法変更" {
			// 今回の請求には含めず、変更先を本人が確認できるよう件数を残す。
			if collect != nil {
				line, _ := rd.FieldPos(0)
				collect(row, 0, line)
			}
			v.Changed++
			continue
		}
		used := strings.TrimSpace(row[2])
		if used == "" {
			v.MissingUse++
		} else if day := statementDate(used); day == "" || day > v.Payment {
			return "", errInvoice
		}
		if value := strings.TrimSpace(row[4]); value == "" {
			v.MissingAmount++
		} else if _, err := bankYen(value, false); err != nil {
			return "", errInvoice
		}
		// Ｃリの利用額から今回・次回の支払額を推定しない。
		if pendingJCB(row) {
			if used == "" || strings.TrimSpace(row[4]) == "" {
				return "", errInvoice
			}
			v.PendingPayment++
			if collect != nil {
				line, _ := rd.FieldPos(0)
				collect(row, 0, line)
			}
			continue
		}
		n, err := bankYen(strings.TrimSpace(row[8]), false)
		if err != nil || n < -999999999 || n > 999999999 {
			return "", errInvoice
		}
		if n < 0 {
			v.Refunds++
		}
		if collect != nil {
			line, _ := rd.FieldPos(0)
			collect(row, n, line)
		}
		amounts[n]++
		total += n
		v.Count++
	}
	if !r.checkInvoice(v) || total != v.Amount {
		return "", errInvoice
	}
	if screen != nil && v.verifyJCB(screen, amounts) != nil {
		return "", errInvoice
	}
	return v.csv(r.Service), nil
}

func pendingJCB(row []string) bool {
	return strings.TrimSpace(row[8]) == "" && strings.TrimSpace(row[5]) == "Ｃリ" && strings.TrimSpace(row[7]) == ""
}
