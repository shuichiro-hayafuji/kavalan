package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
	"golang.org/x/text/encoding/japanese"
)

const jcbCSV = `,,今回のお支払日,2032/02/15
,,今回のお支払金額合計(￥),144
,,国内ご利用金額合計(￥),230
,,海外ご利用金額合計(￥),0
架空の識別情報
ご利用者,カテゴリ,ご利用日,ご利用先など,ご利用金額(￥),支払区分,今回回数,訂正サイン,お支払い金額(￥),国内／海外,摘要,備考
見本,見本, 2031/12/19,架空店,130,スキップ,,,40,国内,見本,
見本,見本,2032/01/15,架空店,100,１回,,,100,国内,,
,見本,,手数料,,その他,,,4,国内,,
見本,見本,2032/01/10,変更先,80,その他,,支払方法変更,,国内,,
`
const jcbScreen = `{"Confirmed":true,"Payment":"2032-02-15","Amount":144,"Items":[{"Kind":"payment","Yen":4},{"Kind":"payment","Yen":100},{"Kind":"skip","Yen":40}]}`

func jcbFiles(t *testing.T, csv, proof string) string {
	t.Helper()
	var path bytes.Buffer
	if err := run([]string{"begin", t.TempDir(), "myjcb", "demo-jcb", "2032-02-01", "2032-02-28"}, &path); err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(path.String())
	raw, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(strings.ReplaceAll(csv, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "myjcb.csv"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if proof != "" {
		if err = os.WriteFile(filepath.Join(dir, "bill.json"), []byte(proof), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMyJCBInvoice(t *testing.T) {
	b, post, _ := handoff(t)
	for _, proof := range []string{"", jcbScreen} {
		tr := finish(t, jcbFiles(t, jcbCSV, proof), "myjcb_csv", "saved")
		if strings.Contains(tr.CSV, "架空") || strings.Contains(tr.CSV, "130") || strings.Contains(tr.CSV, "変更先") {
			t.Fatal("detail exposed")
		}
		var result struct {
			Batch   *consult.CSVReview
			Invoice *statement.Invoice
		}
		post("statement", map[string]any{"Version": "v1", "Transfer": tr}, &result, 200)
		v := result.Invoice
		if result.Batch != nil || v == nil || v.Service != "myjcb" || v.Amount != 144 || v.Count != 3 || v.Changed != 1 || v.MissingUse != 1 || v.MissingAmount != 1 || v.Payment != "2032-02-15" || v.ScreenVerified != (proof != "") {
			t.Fatal("incorrect invoice", v)
		}
		if proof == "" {
			if v.SkipCount != 0 || v.SkipYen != 0 {
				t.Fatal("inferred skip")
			}
			continue
		}
		if v.SkipCount != 1 || v.SkipYen != 40 {
			t.Fatal("skip amount")
		}
		// 登録済みの見込みと請求総額を重ねず、差額の支払先が不明なら保留する。
		rule := consult.Series{ID: "skip", Category: "後払い", First: "2031-12-19", Last: "2031-12-19", Card: v.Card, Every: 1, MonthsLater: 2, PaymentDay: 15, Yen: -130}
		bill := consult.Bill{Card: v.Card, Payment: v.Payment, Confirmed: true, Amount: v.Amount}
		in := consult.ScheduleInput{Version: "v1", Rules: []consult.Series{rule}, Bills: []consult.Bill{bill}}
		review, err := b.ReviewSchedule(in)
		if err != nil || len(review.Schedule.Lines) != 1 || !review.Schedule.Lines[0].Review || review.After.Forecast.Days[2].Closing != 56 {
			t.Fatal("unassigned coverage", err)
		}
		b.Discard(review.ID)
		key := review.Schedule.Lines[0].Key
		in.Bills[0].Included = map[string]int64{key: v.SkipYen}
		in.Bills = append(in.Bills, consult.Bill{Card: v.Card, Payment: "2032-03-15", Amount: 90, Included: map[string]int64{key: 90}})
		review, err = b.ReviewSchedule(in)
		if err != nil || review.Schedule.Lines[0].Remaining != 0 || review.After.Forecast.Days[2].Closing != 56 {
			t.Fatal("skip counted twice", err)
		}
		saved, err := b.Import(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "jcb"})
		if err != nil || saved.Current.Forecast.Days[3].Closing != 56 {
			t.Fatal("confirm", err)
		}
		in.Version = saved.Version
		again, err := b.ReviewSchedule(in)
		if err != nil || again.ID != "" {
			t.Fatal("duplicate", err)
		}
	}
}

func TestRejectUnverifiedJCB(t *testing.T) {
	for name, input := range map[string][2]string{
		"missing payment": {strings.Replace(jcbCSV, ",4,国内", ",,国内", 1), ""},
		"bad date":        {strings.Replace(jcbCSV, "2031/12/19", "2032/03/19", 1), ""},
		"wrong month":     {strings.Replace(jcbCSV, "2032/02/15", "2032/03/15", 1), ""},
		"no header":       {strings.Replace(jcbCSV, "お支払い金額", "利用金額", 1), ""},
		"missing fee":     {strings.Replace(jcbCSV, ",4,国内", ",0,国内", 1), ""},
		"other month":     {jcbCSV, strings.Replace(jcbScreen, "02-15", "03-15", 1)},
		"wrong total":     {jcbCSV, strings.Replace(jcbScreen, "144", "100", 1)},
		"not final":       {jcbCSV, strings.Replace(jcbScreen, "true", "false", 1)},
		"wrong amounts":   {jcbCSV, strings.NewReplacer(":100}", ":101}", ":40}", ":39}").Replace(jcbScreen)},
		"unknown":         {jcbCSV, strings.Replace(jcbScreen, "skip", "unknown", 1)},
		"stale":           {jcbCSV, jcbScreen},
	} {
		t.Run(name, func(t *testing.T) {
			dir := jcbFiles(t, input[0], input[1])
			if name == "stale" {
				old := time.Now().Add(-time.Hour)
				if err := os.Chtimes(filepath.Join(dir, "bill.json"), old, old); err != nil {
					t.Fatal(err)
				}
			}
			if finish(t, dir, "myjcb_csv", "invalid_file").CSV != "" {
				t.Fatal("invalid invoice")
			}
		})
	}
}
