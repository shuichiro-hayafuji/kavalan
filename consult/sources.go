package consult

import (
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// Source は実行した操作から作る。モデルの返答や照会結果の原文は複製しない。
type Source struct {
	Title, Scope, Detail string
	FactQuery            *Query `json:",omitempty"`
}

func source(title, scope, detail string) Source {
	return Source{Title: title, Scope: scope, Detail: detail}
}

func sourcePeriod(start, end string) string {
	if start == end {
		return start
	}
	return start + "〜" + end
}

func selectionSource(q Query, r Selection) Source {
	category := q.Category
	if category == "" {
		category = "全費目"
	}
	scope := category + " ・ " + sourcePeriod(q.Start, q.End)
	switch q.Kind {
	case "recurring_increase":
		return source("継続支出の増額", scope, r.Increases.description())
	case "recurring_stop":
		return source("継続支出の終了試算", category+" ・ "+sourcePeriod(r.Start, r.End), "利用日が"+q.Start+"より後の支払見込みだけを除外。請求に含まれる分、照合済みの明細、確定分は残します。"+r.Stop.Description(category))
	case "recurring_change", "recurring_period":
		detail := "繰り返し予定だけを集計。利用額と決済額は合算しません。"
		if r.Recurring != nil {
			if prev := r.Recurring.Previous; prev != nil {
				detail += fmt.Sprintf(" 前期（%s）は利用%d円、決済%d円、未確認%d円。", sourcePeriod(prev.Start, prev.End), prev.Used, prev.Due, prev.Pending)
			}
			current := r.Recurring.Current
			detail += fmt.Sprintf(" 対象期（%s）は利用%d円、決済%d円（うち見込み%d円）、未確認%d円。", sourcePeriod(current.Start, current.End), current.Used, current.Due, current.Estimated, current.Pending)
			detail += r.Recurring.Missing
			for i, v := range r.Recurring.Changes {
				if i == 8 {
					detail += "ほかの変更もあります。"
					break
				}
				detail += fmt.Sprintf(" %s　%s（利用%+d円、決済%+d円）。", v.Category, v.Reason, v.UsedDelta, v.DueDelta)
			}
		}
		return source("継続支出の利用と決済", category+" ・ "+sourcePeriod(r.Start, r.End), detail)
	case "payment_mix", "payment_mix_period", "payment_mix_pair":
		return source("購入と資金移動", category+" ・ "+sourcePeriod(r.Start, r.End), "購入は利用日で集計。全費目の場合のみ、照会範囲の購入に使ったチャージとATM出金を移動日に一度だけ集計します。範囲外の移動は含めません。差額には範囲外の購入が含まれる場合があり、手元の残高は分かりません。")
	case "spending", "spending_period":
		return source("購入実績とカード引落", category+" ・ "+sourcePeriod(r.Start, r.End), "登録した購入を利用日で集計。カード引落は購入分だけを別に集計し、見込み分を区別。品名と明細IDは含めません。")
	case "ledger_period", "ledger_pair", "ledger_range":
		return source("利用日基準の収支", sourcePeriod(r.Start, r.End), r.LedgerDescription(q.Kind == "ledger_pair"))
	case "month_ends", "period_ends", "before_paydays", "period_cash":
		return source(BalanceDateTitle(q.Kind), sourcePeriod(q.Start, q.End), r.BalanceDates.Description(q.Kind))
	case "invoice_revision":
		return source("カード請求の前回比", scope, r.InvoiceDescription(false))
	case "invoice_month_change":
		return source("カード請求の前月比", scope, r.InvoiceDescription(true))
	case "invoices":
		detail := fmt.Sprintf("残高計算に反映する請求%d件。", len(r.Invoices))
		for _, v := range r.Invoices {
			detail += " " + v.Description()
		}
		return source("カード請求の内訳", scope, detail)
	case "estimated_income":
		return source("見込み入金", scope, fmt.Sprintf("計算対象の見込み入金%d件。", len(r.Facts)))
	case "facts":
		counts := r.factCounts()
		detail := fmt.Sprintf("確定%d件、見込み%d件、未確認%d件。残高計算の対象外は%d件。", counts.Confirmed, counts.Estimated, counts.Unknown, len(r.Excluded))
		if counts.Undated > 0 {
			detail += fmt.Sprintf("日付未定の%d件を含みます。", counts.Undated)
		}
		if len(r.Links) > 0 {
			outside := 0
			for _, link := range r.Links {
				if link.CSV == "" || link.Scheduled == "" {
					outside++
				}
			}
			detail += fmt.Sprintf("照合済み%d組。うち片方が照会範囲外の組は%d組です。", len(r.Links), outside)
		}
		return Source{Title: "入出金予定", Scope: scope, Detail: detail, FactQuery: &q}
	case "budget_refs":
		return source("予算の検索", scope, fmt.Sprintf("該当%d件。費目名と予算IDのみ。", len(r.Refs)))
	case "budget_slots":
		return source("予算が未設定の期間", scope, fmt.Sprintf("未設定は%d区間です。期間全体が未設定で新しい予算を作れるのは%d件です。", len(r.BudgetGaps), len(r.Slots)))
	case "budget_pair":
		return source("今月と翌月の予算比較", category+" ・ "+sourcePeriod(r.Start, r.End), "予算、利用日ごとの実績合計、予算残、方針を確認。引落額の再加算と余りの繰り越しなし。"+r.BudgetPair.Missing)
	case "policy_period":
		return source("予算残と支出方針", category+" ・ "+sourcePeriod(r.Start, r.End), fmt.Sprintf("該当予算%d件。休止や未設定を含め、適用期間を%d区間に分けて確認。", len(r.Budgets), len(r.PolicySpans)))
	case "policies":
		return source("予算残と支出方針", scope, fmt.Sprintf("該当予算%d件、記入済みの方針%d件。", len(r.Budgets), len(r.Policies)))
	default:
		return source("予算", scope, fmt.Sprintf("対象期間と重なる予算%d件の上限、利用済み額、支払条件。", len(r.Budgets)))
	}
}

func shoppingSource(a Advice) Source {
	detail := "予算残、支出方針、支払日の残高と不足。"
	if a.Later != nil {
		detail += "延期候補日 " + a.Later.Date + " の予算残、方針と残高も確認。"
	}
	return source("買い物の試算", a.Category+" ・ 利用 "+a.Use+"、支払い "+a.Payment, detail)
}

func (r Selection) factCounts() domain.FactCounts {
	var c domain.FactCounts
	for _, f := range r.Facts {
		c.Observe(domain.Fact(f))
	}
	return c
}

// factNotice は個別の明細や推論の断定を複製せず、照会条件と確認状況を伝える。
func (r Selection) factNotice(src Source) string {
	c := r.factCounts()
	if c.AllConfirmed() {
		return ""
	}
	if c.Empty() {
		return src.Scope + "に該当する入出金予定がありません。実際の入出金がゼロとは限りません。"
	}
	note := src.Scope + "\n" + r.FactSummary() + fmt.Sprintf("確定%d件、見込み%d件、未確認%d件です。", c.Confirmed, c.Estimated, c.Unknown)
	if c.Undated > 0 {
		note += fmt.Sprintf("日付未定の予定が%d件あります。", c.Undated)
	}
	if c.MissingAmount > 0 {
		note += fmt.Sprintf("金額が未入力の予定が%d件あります。", c.MissingAmount)
	}
	if c.Unknown > 0 {
		return note + "未確認の予定は残高計算に含めていません。"
	}
	return note + "見込みの金額は今後変わる可能性があります。"
}

// FactSummary は照会対象の件数と、残高計算に使う件数を区別する。
func (r Selection) FactSummary() string {
	if len(r.Facts) == 0 {
		return "指定した条件の入出金は見つかりませんでした。費目名と期間を確認してください。"
	}
	msg := fmt.Sprintf("照会した%d件のうち、残高計算に使うのは%d件です。", len(r.Facts), len(r.Facts)-len(r.Excluded))
	if len(r.Links) == 0 {
		msg += "照合済みの組はありません。未照合の重複は判断できません。"
	} else {
		msg += fmt.Sprintf("照合済みの%d組は予定を重ねて計上しません。", len(r.Links))
		for _, l := range r.Links {
			if l.CSV == "" || l.Scheduled == "" {
				msg += "照会範囲外の取引があります。"
				break
			}
		}
	}
	return msg
}

// 回答の根拠はこの質問で取得した結果に限定する。
func financeSummary(sources []Source) string {
	if len(sources) == 0 {
		return "今回は家計の記録を照会していません。確認したい期間や費目を教えてください。"
	}
	lines := []string{"今回の照会と試算の結果です。未登録の支出や収入は含みません。"}
	for _, src := range sources {
		lines = append(lines, src.Title+"（"+src.Scope+"）"+src.Detail)
	}
	return strings.Join(lines, "\n")
}
