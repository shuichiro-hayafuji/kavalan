package consult

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"
)

// 直前の版の最終候補だけを短時間参照する。質問文やAIの回答は引き継がない。
// 日額や配分の指定を残し、古い補填額や期限は比較にだけ使う。
type dailyBasis struct {
	period             *budgetUnit
	budgetID, offsetID string
	yen                int64
}

type expiredProposal struct {
	expires         time.Time
	expenses        []expenseTrial
	allocation      *AllocationRequest
	localAllocation bool
	daily           *dailyBasis
	revision        uint64
	alternatives    [][]Difference
	coverage        []Coverage
}
type previousBook struct {
	expires      time.Time
	version      string
	proposals    map[string]expiredProposal
	changes      []string
	incompatible bool
}

type refreshedProposal struct {
	ThreadID string
	Reply    Reply
}

func factDescription(s Snapshot, f Fact) string {
	if f.ID == "" {
		return "登録なし"
	}
	date := f.Date
	if date == "" {
		date = "日付未定"
	}
	amount := "金額未定"
	if f.Yen != nil {
		amount = fmt.Sprintf("%d円", *f.Yen)
	}
	status := map[string]string{"confirmed": "確定", "estimated": "見込み", "unknown": "未確認"}[f.Confidence]
	if s.linked[f.ID] != "" {
		status += "・明細と照合済み"
	} else if s.Evidence[f.ID].Included {
		status += "・残高に反映済み"
	}
	return strings.Join([]string{date, f.Category, amount, status}, " ")
}

func changedInputs(old, now Snapshot) ([]string, bool) {
	var lines []string
	if old.since() != now.since() || old.End != now.End || old.Anchor != now.Anchor || old.AsOf != now.AsOf || old.Opening != now.Opening {
		lines = append(lines, fmt.Sprintf("基準残高・予測期間　%s〜%s %d円 → %s〜%s %d円", old.since(), old.End, old.Opening, now.since(), now.End, now.Opening))
	}
	if !reflect.DeepEqual(old.Budgets, now.Budgets) {
		lines = append(lines, "予算の設定または利用済み額が変わりました。")
	}
	if !reflect.DeepEqual(old.Policies, now.Policies) || !reflect.DeepEqual(old.DefaultPolicies, now.DefaultPolicies) || !reflect.DeepEqual(old.PolicyWindows, now.PolicyWindows) {
		lines = append(lines, "支出方針が変わりました。")
	}
	blocked := len(lines) > 0
	prior := map[string]Fact{}
	for _, f := range old.Facts {
		prior[f.ID] = f
	}
	n := 0
	add := func(a, b Fact) {
		n++
		if n <= 20 {
			lines = append(lines, factDescription(old, a)+" → "+factDescription(now, b))
		}
	}
	for _, f := range now.Facts {
		a := prior[f.ID]
		delete(prior, f.ID)
		if !reflect.DeepEqual(a, f) || old.Evidence[f.ID].Included != now.Evidence[f.ID].Included || old.linked[f.ID] != now.linked[f.ID] {
			add(a, f)
		}
	}
	for _, f := range old.Facts {
		if _, ok := prior[f.ID]; ok {
			add(f, Fact{})
		}
	}
	if n > 20 {
		lines = append(lines, fmt.Sprintf("ほか%d件の変更があります。最新の記録を確認してください。", n-20))
		blocked = true
	}
	if len(lines) == 0 {
		lines = append(lines, "家計の版が変わりました。予測に使う入出金と予算額に変更はありません。")
	}
	return lines, blocked
}

// 呼び出し側はBookのロックを保持する。採用済みの相談は再提案しない。
func (b *Book) retireThreads(updated Snapshot, adopted *Thread) {
	b.previous = nil
	updatedAt := time.Now()
	prev := &previousBook{version: b.state.Version, expires: domain.RecheckUntil(updatedAt, time.Time{}), proposals: map[string]expiredProposal{}}
	for id, t := range b.threads {
		if t == adopted {
			// Adopt がこの相談のロックを保持している。
			t.retired = true
			t.forgetReply()
			continue
		}
		t.mu.Lock()
		t.retired = true
		t.forgetReply()
		if t.expired() {
			t.mu.Unlock()
			continue
		}
		expires := domain.RecheckUntil(updatedAt, t.expires)
		if t.version == b.state.Version && len(t.expenseOptions) > 0 {
			prev.proposals[id] = expiredProposal{expires: expires, revision: t.revision, expenses: t.expenseOptions}
		} else if t.version == b.state.Version && len(t.previous) > 0 && len(t.coverages) > 0 {
			var item historyItem
			if json.Unmarshal([]byte(t.previous[len(t.previous)-1]), &item) == nil && len(item.Alternatives) == len(t.coverages) {
				old := expiredProposal{expires: expires, allocation: t.allocation, localAllocation: item.LocalAllocation, revision: t.revision, alternatives: item.Alternatives, coverage: t.coverages}
				if d := item.Daily; d != nil && len(item.Alternatives) == 1 {
					old.daily = &dailyBasis{budgetID: d.BudgetID, yen: d.Yen}
					if d.Offset != nil {
						old.daily.offsetID = d.Offset.BudgetID
					}
				}
				if old.daily == nil && len(item.Alternatives) == 1 {
					if t.recheckedBasis != nil {
						old.daily = t.recheckedBasis
					} else if u := t.unit; u != nil && u.kind != dailyRate && u.offset != "" {
						old.daily = &dailyBasis{period: u, budgetID: u.id, offsetID: u.offset}
					}
				}
				prev.proposals[id] = old
			}
		}
		t.mu.Unlock()
	}
	if len(prev.proposals) > 0 {
		prev.changes, prev.incompatible = changedInputs(b.state, updated)
		b.previous = prev
	}
	b.threads = map[string]*Thread{}
}

// 元の案の総額を固定し、入出金だけを更新して日額の根拠を再計算する。
func (s Snapshot) recheckDaily(basis *dailyBasis, rows []Difference) (*DailyConversion, *offsetReview, error) {
	if basis == nil {
		return nil, nil, nil
	}
	latest, offset, keep, e := s.latestOffset(*basis, rows)
	if e != nil {
		return nil, nil, e
	}
	daily := latest.Result.Daily
	if offset == nil {
		return daily, nil, nil
	}
	var reduction int64
	for _, d := range rows {
		if d.ID == offset.BudgetID {
			reduction = d.Before - d.After
		}
	}
	if reduction < 0 {
		return nil, nil, ErrChange
	}
	if reduction == offset.Reduction {
		return daily, nil, nil
	}
	review := &offsetReview{basis: *basis, original: rows, latest: offset.Reduction, keep: keep, previous: reduction, category: offset.Category}
	if daily != nil {
		daily.Offset.Reduction = reduction
	}
	return daily, review, nil
}

func (b *Book) recheck(c Choice) (refreshedProposal, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	old, err := b.previousChoice(c)
	if err != nil {
		return refreshedProposal{}, err
	}
	if c.Number > len(old.alternatives) {
		return refreshedProposal{}, ErrStale
	}
	prev := b.previous
	rows := old.alternatives[c.Number-1]
	if len(rows) == 0 {
		return refreshedProposal{}, ErrChange
	}
	s := b.state
	r := Reply{Rechecked: true, Version: s.Version, LocalPreview: true, Text: "家計が更新されたため、元の案は反映していません。\n" + strings.Join(prev.changes, "\n")}
	if prev.incompatible {
		r.Text += "\n条件が変わったため、最新の記録で相談し直してください。"
		return refreshedProposal{Reply: r}, nil
	}
	daily, review, e := s.recheckDaily(old.daily, rows)
	if e != nil {
		return refreshedProposal{}, e
	}
	p, e := s.previousProposal(rows, daily)
	if e != nil {
		return refreshedProposal{}, e
	}
	if !reflect.DeepEqual(p.Result.Differences, rows) {
		return refreshedProposal{}, ErrChange
	}
	before, after := old.coverage[c.Number-1], p.Result.Impact.Proposed
	deadline := func(v Coverage) string {
		if v.FirstDeadline == "" {
			return "なし"
		}
		return v.FirstDeadline
	}
	r.Text += fmt.Sprintf("\n同じ予算案を最新の入出金で再試算しました。登録済みの見込み入金を含め、仮の副業入金やカード振替は含めていません。\n必要な追加手取り　%d円 → %d円\n最初の補填期限　%s → %s\n内容を確認してから反映してください。", before.Total, after.Total, deadline(before), deadline(after))
	if review != nil {
		if old.daily.period != nil {
			r.Text += "\n" + review.keep
		}
		r.Text += fmt.Sprintf("\n%sの減額は元の案の%d円を維持しました。最新の入出金で不足を減らすために有効な減額は%d円です。", review.category, review.previous, review.latest)
	}
	r.Revision = 1
	r.Proposals = []Proposal{p}
	r.Sources = []Source{source("最新の家計で再試算", sourcePeriod(s.since(), s.End), "本人が選んだ予算額を維持。変更された入出金は外部AIに送信していません。")}
	if old.localAllocation && old.allocation != nil {
		if err := s.reallocate(&r, *old.allocation); err != nil {
			return refreshedProposal{}, err
		}
	}
	s.checkChatBudgets(&r)
	r.draftChoices(s)
	if review != nil {
		r.DraftChoices = append([]string{adjustOffset}, r.DraftChoices...)
	}
	id, e := identifier()
	if e != nil {
		return refreshedProposal{}, e
	}
	var options [][]Difference
	var coverages []Coverage
	for _, option := range r.Proposals {
		options = append(options, option.Result.Differences)
		coverages = append(coverages, option.Result.Impact.Proposed)
	}
	data, e := json.Marshal(historyItem{LocalHold: rows[0].Hold != nil, LocalAllocation: old.localAllocation, Daily: daily, Question: "選択した案を最新の家計で再試算", Answer: "未反映の予算案です。", Alternatives: options})
	if e != nil {
		return refreshedProposal{}, e
	}
	if err := b.installFollowUp(id, &Thread{recheckedBasis: old.daily, allocation: r.allocation, offset: review, version: s.Version, revision: 1, previous: []string{string(data)}, coverages: coverages}); err != nil {
		return refreshedProposal{}, err
	}
	return refreshedProposal{id, r}, nil
}

// 呼び出し側が家計のロックを保持し、案の種類ごとに番号の上限を照合する。
func (b *Book) previousChoice(c Choice) (expiredProposal, error) {
	prev := b.previous
	now := time.Now()
	if prev == nil || !now.Before(prev.expires) {
		b.previous = nil
		return expiredProposal{}, ErrStale
	}
	if prev.version != c.Version || c.OperationID == "" || len(c.OperationID) > 128 {
		return expiredProposal{}, ErrStale
	}
	if _, ok := b.completed[c.OperationID]; ok {
		return expiredProposal{}, ErrConflict
	}
	if _, ok := b.imports[c.OperationID]; ok {
		return expiredProposal{}, ErrConflict
	}
	old, ok := prev.proposals[c.ThreadID]
	session := domain.Session{Version: prev.version, Revision: old.revision, Expires: old.expires}
	if !ok || !session.CanRecheck(now, c.Version, c.Revision, c.Number) {
		return expiredProposal{}, ErrStale
	}
	return old, nil
}
