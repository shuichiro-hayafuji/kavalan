package consult

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// 本人の記録画面からのみ受け付ける。相談モデルに書き込み操作を公開しない。
type correction struct {
	Date, Version, Text, Target string
	Revision                    int
}
type correctionOption struct{ Key, Label string }
type correctionResult struct {
	Applied bool
	Message string
	Options []correctionOption
}
type correctionCandidate struct {
	option correctionOption
	change Intake
	after  string
}

const correctionEnd = `に(?:して|直して|訂正して|訂正|変更して|変更|修正して|修正)?[。]?$`
const decimalAmount = `([0-9]{1,6}(?:[.][0-9]{1,3})?)`

var weightCorrection = regexp.MustCompile(`^体重(?:を|は) *` + decimalAmount + ` *(?:[kK][gG]|キロ|キログラム) *` + correctionEnd)
var priceCorrection = regexp.MustCompile(`^(.+?)の(?:支出|購入額|金額)(?:を|は) *([0-9]{1,9}|[0-9]{1,3}(?:,[0-9]{3}){1,2}) *円 *` + correctionEnd)
var mealCorrection = regexp.MustCompile(`^(?:(朝|昼|夜|間食)(?:食)?の)?(.+?)(?:を|は) *` + decimalAmount + ` *([^0-9.、。 ]{1,10}) *` + correctionEnd)

func thousandths(raw string) int64 {
	n, f, _ := strings.Cut(raw, ".")
	v, _ := strconv.ParseInt(n+(f + "000")[:3], 10, 64)
	return v
}
func quantity(v int64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%03d", v/1000, v%1000), "0"), ".")
}
func (s Snapshot) correctionChoices(q correction, text string) ([]correctionCandidate, string) {
	var options []correctionCandidate
	if m := priceCorrection.FindStringSubmatch(text); m != nil {
		amount, _ := strconv.ParseInt(strings.ReplaceAll(m[2], ",", ""), 10, 64)
		if amount <= 0 {
			return nil, "購入額を1円以上で指定してください。"
		}
		for _, p := range s.Purchases {
			if p.Use != q.Date || p.Label != strings.TrimSpace(m[1]) {
				continue
			}
			method := map[string]string{"card": "カード", "debit": "即時払い", "atm": "現金", "charge": "チャージ"}[p.Method]
			before := fmt.Sprintf("%s ・ %d円 ・ %s", p.Label, p.Amount, method)
			for _, budget := range s.Budgets {
				if budget.ID == p.BudgetID {
					before += " ・ " + budget.Category
				}
			}
			change := PurchaseChange{Purchase: p}
			for _, f := range s.Facts {
				if f.ID == p.PaymentID {
					change.PaymentDate = f.Date
					before += " ・ " + f.Date + "支払"
				}
			}
			change.Purchase.Amount = amount
			options = append(options, correctionCandidate{correctionOption{sum([]byte("purchase/" + p.ID)), before}, Intake{Purchase: &change}, fmt.Sprintf("%d円", amount)})
		}
		return options, "この日の購入実績に同じ名前がありません。購入名を確認してください。"
	}
	if m := mealCorrection.FindStringSubmatch(text); m != nil {
		items, _, e := s.stock()
		if e != nil {
			return nil, "食事の記録を確認してください。"
		}
		amount := thousandths(m[3])
		if amount <= 0 {
			return nil, "食べた量を0より大きい値で指定してください。"
		}
		for _, meal := range s.Food.Meals {
			item := items[meal.ItemID]
			if meal.Date != q.Date || meal.Skipped || item.Name != strings.TrimSpace(m[2]) || item.Unit != m[4] || (m[1] != "" && m[1] != meal.Slot) {
				continue
			}
			before := meal.Slot + "の" + item.Name + " ・ " + quantity(meal.Units) + item.Unit
			key := sum([]byte("meal/" + meal.ID))
			meal.Units = amount
			options = append(options, correctionCandidate{correctionOption{key, before}, Intake{Food: &FoodChange{Meals: []Meal{meal}}}, quantity(amount) + item.Unit})
		}
		return options, "この日の食事に一致する記録がありません。時間帯、食品名、単位を確認してください。"
	}
	return nil, "訂正したい記録と新しい値を一つ指定してください。例「体重を62.3kgに」「昼のパンを0.5個に」「パンの支出を350円に」"
}

func (b *Book) correct(q correction) (correctionResult, error) {
	return b.correctAs(application.Owner, q)
}
func (b *Book) correctAs(actor application.Authority, q correction) (correctionResult, error) {
	if actor != application.Owner {
		return correctionResult{}, ErrUnauthorized
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var out correctionResult
	if !validDay(q.Date) || q.Version == "" || utf8.RuneCountInString(q.Text) > 200 || len(q.Target) > 64 {
		return out, ErrCandidate
	}
	raw, _ := json.Marshal(q)
	op := "correction/" + sum(raw)
	_, daily := b.daily.operations[op]
	_, ledger := b.imports[op]
	if daily || ledger {
		return correctionResult{Applied: true, Message: "この訂正は反映済みです。最新の記録を表示します。"}, nil
	}
	text := strings.TrimSpace(q.Text)
	if m := weightCorrection.FindStringSubmatch(text); m != nil {
		if q.Revision != b.daily.revision || q.Target != "" {
			return out, ErrStale
		}
		old := b.daily.weights[q.Date]
		value := thousandths(m[1])
		switch {
		case old == 0:
			out.Message = "選択した日に体重の記録がありません。測定日を確認してください。"
		case value < 1 || value > 999999:
			out.Message = "体重を0.001〜999.999kgで指定してください。"
		case value == int64(old):
			out.Message = "登録済みの体重と同じです。"
		default:
			if _, e := b.saveDay(DayChange{OperationID: op, Date: q.Date, OriginalDate: q.Date, Grams: int(value), Revision: q.Revision}, false); e != nil {
				return out, e
			}
			out.Applied = true
			out.Message = "体重を" + quantity(int64(old)) + "kgから" + quantity(value) + "kgに訂正しました。"
		}
		return out, nil
	}
	if q.Version != b.state.Version {
		return out, ErrStale
	}
	options, hint := b.state.correctionChoices(q, text)
	if len(options) == 0 {
		out.Message = hint
		return out, nil
	}
	if len(options) > 1 {
		seen := map[string]bool{}
		for _, o := range options {
			if seen[o.option.Label] {
				out.Message = "同じ内容の候補を区別できません。元の記録を確認してください。"
				return out, nil
			}
			seen[o.option.Label] = true
		}
	}
	if q.Target == "" && len(options) > 1 {
		out.Message = "どの記録を訂正しますか？"
		for _, o := range options {
			out.Options = append(out.Options, o.option)
		}
		return out, nil
	}
	for _, o := range options {
		if q.Target != "" && q.Target != o.option.Key {
			continue
		}
		in := o.change
		in.Version = q.Version
		if p := in.Purchase; p != nil && (b.state.linked[p.Purchase.PaymentID] != "" || b.state.Evidence[p.Purchase.PaymentID].Included) {
			out.Message = "明細と照合済みか、基準残高に含まれる購入です。「購入実績と予算残」で支払元を確認してください。"
			return out, nil
		}
		review, state, count, e := clone(b.state).inspect(in)
		if errors.Is(e, ErrCandidate) || len(review.Pairs) > 0 {
			out.Message = "購入実績の重複や支払元を確認してください。"
			if in.Food != nil {
				out.Message = "記録できる残量を確認してください。"
			}
			return out, nil
		}
		if e != nil {
			return out, e
		}
		if count == 0 {
			out.Message = "登録済みの値と同じです。"
			return out, nil
		}
		id, e := b.stage(state, count)
		if e != nil {
			return out, e
		}
		defer b.pending.Discard(id)
		if _, e = b.importLocked(actor, ConfirmImport{id, q.Version, op}); e != nil {
			return out, e
		}
		out.Applied = true
		out.Message = o.option.Label + " → " + o.after + "（訂正済み）"
		return out, nil
	}
	return out, ErrStale
}
