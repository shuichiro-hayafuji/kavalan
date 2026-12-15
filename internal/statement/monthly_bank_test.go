package statement

import (
	"golang.org/x/text/encoding/japanese"
	"reflect"
	"strings"
	"testing"
)

func TestMonthlyBank(t *testing.T) {
	header := "年月日,お引出し,お預入れ,お取り扱い内容,残高,メモ,ラベル\n"
	jan := "2032/1/10,200,,水道,4800,記録専用,分類専用\n"
	card := "2032/1/11,100,,ＪＣＢ,4700,,\n"
	credit := "2032/1/15,,800,入金専用,5500,,\n"
	feb := "2032/2/10,200,,水道,5300,,\n"
	newer := "2032/3/10,200,,水道,5100,,\n"
	first, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(header + jan + card + credit + feb))
	if err != nil {
		t.Fatal(err)
	}
	second := []byte(header + newer + feb + credit + card)
	r, e := MonthlyCharges("smbc", "bank", [][]byte{first, second}, "2032-03-10")
	if e != nil || r.Overlaps != 1 || r.Excluded != 4 || r.Files[0].Inspected != 2 || r.Files[1].Inspected != 0 || len(r.Origins) != 2 || strings.Count(r.CSV, "bank,bank,") != 3 {
		t.Fatal(e, r)
	}
	for _, v := range []string{"4800", "5300", "ＪＣＢ", "入金専用", "記録専用", "分類専用"} {
		if strings.Contains(r.CSV, v) {
			t.Fatal("不要な列を出力")
		}
	}
	found := false
	for _, loc := range r.Origins {
		if reflect.DeepEqual(loc, []Location{{1, 5}, {2, 3}}) {
			found = true
		}
	}
	if !found {
		t.Fatal(r.Origins)
	}
	repeat := []byte(header + jan + "2032/1/10,,200,入金,5000,,\n" + jan)
	if out, e := MonthlyCharges("smbc", "bank", [][]byte{first, repeat}, "2032-03-10"); e == nil || out.CSV != "" {
		t.Fatal(e, out)
	}
	bad := []byte(header + feb + strings.Replace(newer, "5100", "5101", 1))
	if out, e := MonthlyCharges("smbc", "bank", [][]byte{first, bad}, "2032-03-10"); e == nil || out.CSV != "" || !strings.HasPrefix(e.Error(), "ファイル2") {
		t.Fatal(e, out)
	}
	for _, v := range []string{"ｼﾞｪｰｼｰﾋﾞｰ", "三井住友ｶｰﾄﾞ", "Ａｍｅｘ", "V I S A", "アメリカン エキスプレス"} {
		if !CardSettlement(v) {
			t.Fatal(v)
		}
	}
}
