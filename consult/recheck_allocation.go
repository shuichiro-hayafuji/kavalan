package consult

import (
	"fmt"
	"reflect"
)

// 引き継ぐのは配分条件だけ。古い解約試算の除外対象は、新しい版の支払いには使わない。
func (s Snapshot) reallocate(r *Reply, q AllocationRequest) error {
	q.Version = s.Version
	latest, e := s.allocate(q, nil)
	if e != nil {
		return e
	}
	r.allocation = &q
	r.Text += "\n食費と対象期間を維持して、最新の登録内容で配分し直しました。解約の仮定は含めません。"
	if q.Reserve != nil {
		r.Text += fmt.Sprintf("%sにあと%d円を確保します。", q.Priority, *q.Reserve)
	} else {
		r.Text += q.Priority + "を優先します。"
	}
	if q.ExcludeEstimatedIncome {
		r.Text += "配分額は見込み入金を除いて決め、反映後の比較には登録済みの見込み入金を含めます。"
	}
	r.Sources = append(r.Sources, latest.Sources...)
	if len(latest.allocationChanges) == 0 {
		r.Text += "\n" + latest.Text
		if len(latest.Sources) != 0 {
			r.Text += "新たに反映する配分案はありません。"
		}
		return nil
	}
	comparison, e := s.Compare(latest.allocationChanges)
	if e != nil {
		return e
	}
	original := r.Proposals[0].Result
	if reflect.DeepEqual(original.Differences, comparison.Differences) {
		r.Text += "再配分しても元の案と同額です。"
		return nil
	}
	r.Proposals = append(r.Proposals, Proposal{Input: Preview{Version: s.Version, Changes: latest.allocationChanges}, Result: comparison})
	r.Reallocated = true
	r.Text += "\n元の配分と最新の配分を比べ、反映する方を選んでください。"
	for _, category := range []string{"日用品", "交際費"} {
		for _, b := range s.Budgets {
			if b.Start != q.Start || b.Category != category {
				continue
			}
			amount := func(c Comparison) int64 {
				for _, d := range c.Differences {
					if d.ID == b.ID {
						return d.After
					}
				}
				return b.Limit
			}
			r.Text += fmt.Sprintf("\n%sの総額　元の配分%d円、最新の配分%d円", category, amount(original), amount(comparison))
		}
	}
	r.Text += fmt.Sprintf("\n必要な追加手取り　元の配分%d円、最新の配分%d円", original.Impact.Proposed.Total, comparison.Impact.Proposed.Total)
	if due := comparison.Impact.Proposed.FirstDeadline; due != "" {
		r.Text += "\n最新の配分でも" + due + "に不足します。"
	}
	return nil
}
