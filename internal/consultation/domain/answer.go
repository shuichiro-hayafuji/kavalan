package domain

import "strings"

// FinanceQuery は照会専用の操作。台帳の確定や画面操作は含めない。
func FinanceQuery(kind string) bool {
	switch kind {
	case "recurring_increase", "recurring_stop", "recurring_period", "recurring_change",
		"spending", "spending_period", "payment_mix", "payment_mix_period", "payment_mix_pair",
		"ledger_period", "ledger_pair", "ledger_range",
		"month_ends", "period_ends", "before_paydays", "period_cash",
		"invoice_revision", "invoice_month_change", "invoices", "estimated_income", "facts",
		"budget_slots", "budget_pair", "policy_period", "budget_refs", "budgets", "policies":
		return true
	}
	return false
}

// NeedsEvidence は自由文の断定を避け、照会結果から回答する。
// 短い応答、聞き返し、提案の表現だけを会話として扱う。
func NeedsEvidence(answer string) bool {
	text := strings.TrimSpace(answer)
	if strings.ContainsAny(text, "0123456789０１２３４５６７８９¥￥$%％円") {
		return true
	}
	body := strings.TrimSuffix(text, "。")
	if strings.EqualFold(body, "ok") {
		return false
	}
	if strings.ContainsAny(body, "。！!\n") {
		return true
	}
	for _, phrase := range []string{"確定", "ゼロ", "見込み", "無料", "済み", "間違いなく", "全額", "保存", "登録", "支払い済", "不要", "反映", "未確認", "完了", "必ず"} {
		if strings.Contains(body, phrase) {
			return true
		}
	}
	// 条件や提案の見出しは短い名詞句に限る。
	label := strings.TrimSuffix(body, "です")
	if len([]rune(label)) <= 16 && !strings.ContainsAny(label, "、,：:") {
		for _, noun := range []string{"回答", "条件", "提案", "補足", "希望", "選択肢", "質問", "相談", "確認事項"} {
			if strings.HasSuffix(label, noun) {
				return false
			}
		}
	}
	for _, suffix := range []string{"？", "?", "の確認を受け付けました", "を教えてください", "を選んでください", "を確認してください", "してみましょう", "してみてください", "するのがおすすめです"} {
		if strings.HasSuffix(body, suffix) {
			return false
		}
	}
	for _, v := range []string{"確認", "試算", "比較", "集計", "照会"} {
		if body == v || body == v+"しました" || body == v+"します" {
			return false
		}
	}
	return true
}
