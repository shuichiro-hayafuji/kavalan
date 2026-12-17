package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestInvoiceAnswer(t *testing.T) {
	s := splitInvoiceFixture(t)
	before := clone(s)
	const feb = `{"Query":{"Kind":"invoices","Start":"2032-02-01","End":"2032-02-29","Category":"A"}}`
	const mar = `{"Query":{"Kind":"invoices","Start":"2032-03-01","End":"2032-03-31","Category":"A"}}`
	const empty = `{"Query":{"Kind":"invoices","Start":"2032-02-01","End":"2032-02-29","Category":"B"}}`
	const revision = `{"Query":{"Kind":"invoice_revision","Start":"2032-02-01","End":"2032-02-29","Category":"A"}}`
	const monthly = `{"Query":{"Kind":"invoice_month_change","Start":"2032-02-01","End":"2032-03-31","Category":"A"}}`
	const facts = `{"Query":{"Kind":"facts","Start":"2032-02-01","End":"2032-02-01","Category":"missing"}}`
	const balance = `{"Query":{"Kind":"period_cash","Start":"2032-02-01","End":"2032-03-31"}}`
	const wrong = `{"Answer":"確定額は777円。支出ゼロです。"}`
	for _, tc := range []struct{ queries, want []string }{
		{[]string{feb}, []string{"40円（確定）", "31円", "20円", "未確認", "別の支出としては加えていません", "購入実績の合計は4円"}},
		{[]string{empty, mar}, []string{"見つかりません", "10円（見込み）", "B ・", "A ・"}},
		{[]string{mar, empty}, []string{"見つかりません", "10円（見込み）"}},
		{[]string{revision, monthly}, []string{"前回の記録なし", "差額は不明", "前月比 -30円"}},
		{[]string{balance, mar}, []string{BalanceDateTitle("period_cash"), "10円（見込み）"}},
		{[]string{facts, mar}, []string{"入出金予定がありません", "10円（見込み）"}},
	} {
		var th Thread
		r, e := th.Discuss(t.Context(), s, 0, "内訳を教えて", cardSteps(t, append(tc.queries, wrong)...))
		if e != nil || len(r.Sources) != len(tc.queries) || strings.Contains(r.Text, "777") || strings.Contains(r.Text, "支出ゼロです") || (len(tc.queries) == 1 && strings.Contains(r.Text, "60円")) {
			t.Fatal(r.Text, e)
		}
		for _, v := range tc.want {
			if !strings.Contains(r.Text, v) {
				t.Fatal(v, r.Text)
			}
		}
		if history := strings.Join(th.previous, ""); strings.Contains(history, "円") || strings.Contains(history, "split") {
			t.Fatal("請求情報が会話履歴に残っています")
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("請求変更")
	}
}
