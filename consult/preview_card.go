package consult

import (
	"fmt"
	"strconv"
	"strings"
)

type cardShift struct {
	category, payment string
	amount, fee       int64
	month             string
	others            []cardShift
}

const cardYen = `(?:[0-9]{1,9}|[0-9]{1,3}(?:,[0-9]{3}){1,2})`

func cardAmount(raw string) int64 {
	n, _ := strconv.ParseInt(strings.ReplaceAll(raw, ",", ""), 10, 64)
	return n
}

// 予算案の上限だけを複製に適用する。実績と採用候補の差分は変えない。
func (s Snapshot) shiftPreview(p Proposal, f *FundingResult, shift *cardShift, delays []IncomeDelay) string {
	trial := s
	trial.Budgets = append([]Budget(nil), s.Budgets...)
	for _, d := range p.Result.Differences {
		for i, b := range trial.Budgets {
			if b.ID == d.ID {
				trial.Budgets[i].Limit = d.After
			}
		}
	}
	var moves []Deferral
	seen := map[string]bool{}
	for _, part := range shift.parts() {
		if seen[part.category] {
			return "同じ費目を複数回指定しています。費目ごとに一つの金額と引落日を指定してください。"
		}
		seen[part.category] = true
		var target Budget
		for _, b := range trial.Budgets {
			if b.Category == part.category && b.Start <= s.since() && b.End >= s.since() {
				if target.ID != "" {
					return "今期の同じ費目が複数あるため、カード払いの対象を特定できません。"
				}
				target = b
			}
		}
		if target.ID == "" {
			return "今期の予算にある費目を指定してください。"
		}
		if msg := part.clarify(target, s.since(), s.End); msg != "" {
			return msg
		}
		moves = append(moves, Deferral{BudgetID: target.ID, Payment: part.payment, Amount: part.amount, Fee: part.fee})
	}
	result, err := trial.funding(FundingRequest{Delays: delays, TrialNet: f.TrialNet, Version: s.Version, AvailableFrom: f.AvailableFrom, ExcludeEstimatedIncome: f.ExcludeEstimatedIncome, Moves: moves}, f.DistinctTrial)
	if err != nil {
		return "変更案の未使用額の範囲で金額を指定し、元の支払日（日割りは期間末）より後、見通しの最終日までの引落日を年月日で入力してください。"
	}
	f.MoveCategories = result.MoveCategories
	f.CardRelief = result.CardRelief
	f.CurrentUndated, f.ProposedUndated = f.ProposedUndated, result.ProposedUndated
	f.Current, f.Proposed, f.Moves = f.Proposed, result.Proposed, result.Moves
	return ""
}

func (c *cardShift) parts() []*cardShift {
	parts := []*cardShift{c}
	for i := range c.others {
		parts = append(parts, &c.others[i])
	}
	return parts
}

func (c cardShift) clone() cardShift {
	c.others = append([]cardShift(nil), c.others...)
	return c
}

func (c cardShift) summary(f FundingResult) string {
	if len(c.others) > 0 {
		return fmt.Sprintf("変更案の今期の%d費目をカード払いに回すと、必要な手取りは%d円から%d円になります。カード払いは試算のみで、予算案を採用しても引落は登録されません。", len(f.Moves), f.Current.Total, f.Proposed.Total)
	}
	return fmt.Sprintf("変更案の今期の%sから%d円をカード払いに回し、%sに手数料%d円を含む%d円を引き落とすと、必要な手取りは%d円から%d円になります。カード払いは試算のみで、予算案を採用しても引落は登録されません。", c.category, c.amount, c.payment, c.fee, c.amount+c.fee, f.Current.Total, f.Proposed.Total)
}
