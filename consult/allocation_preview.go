package consult

import (
	"encoding/json"
	"fmt"
)

const compareAllocation = "この配分で予算を比較"

// 直前の条件から再計算する。差分は採用時の照合に使うため、登録済みの入出金を基準にする。
func (s Snapshot) previewAllocation(q AllocationRequest, stop *stopView) (Reply, error) {
	r, e := s.allocate(q, stop)
	if e != nil || len(r.Sources) == 0 {
		return r, e
	}
	if len(r.allocationChanges) == 0 {
		r.Text += "比較できる予算変更はありません。"
		return r, nil
	}
	c, e := s.Compare(r.allocationChanges)
	if e != nil {
		return Reply{}, e
	}
	r.Proposals = []Proposal{{Input: Preview{Version: s.Version, Changes: r.allocationChanges}, Result: c}}
	r.SpendingChoices = nil
	r.Text = sourcePeriod(c.Differences[0].Start, c.Differences[0].End) + "の配分を使用済み分と合わせ、予算総額で比較します。食費は維持します。"
	if stop != nil || q.ExcludeEstimatedIncome {
		r.Text += "解約や入金除外の仮定は反映せず、登録済みの入出金で再計算しました。直前の仮定での結果は照会の内訳で確認できます。"
	}
	impact := c.Impact
	r.Text += fmt.Sprintf("%sまでに必要な追加手取りは現行%d円、変更案%d円です。", impact.Through, impact.Current.Total, impact.Proposed.Total)
	if impact.Proposed.FirstDeadline != "" {
		r.Text += "変更案での最初の不足日は" + impact.Proposed.FirstDeadline + "です。"
	}
	r.Text += "「予算に反映」を選ぶまで保存しません。"
	r.Sources = append(r.Sources, source("配分と現行予算の比較", sourcePeriod(s.since(), s.End), r.Text))
	return r, nil
}

// 採用判定や追加試算に必要な差分はアプリ側だけに保持する。
func modelHistory(previous []string) []string {
	out := append([]string(nil), previous...)
	for i, raw := range out {
		var item historyItem
		if json.Unmarshal([]byte(raw), &item) != nil {
			continue
		}
		if item.LocalHold {
			out[i] = `{"Question":"未配分の予算","Answer":"アプリ内で確認"}`
			continue
		}
		if item.LocalAllocation {
			out[i] = `{"Question":"生活費の配分","Answer":"アプリ内で確認"}`
		}
	}
	return out
}
