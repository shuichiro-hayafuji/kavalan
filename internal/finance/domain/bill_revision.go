package domain

// BillRevision は同じカード・引落月の直前の登録内容。残高計算には使わない。
// 履歴のない旧データと初回登録は区別する。
type BillRevision struct {
	First             bool
	Payment           string
	Amount            int64
	Confirmed         bool
	AllocationChanged bool
}

type BillChange struct {
	Before     *Bill
	After      Bill
	Revision   BillRevision
	Delta      int64
	ReleaseFee bool
}

// CompareBills は展開済みの請求を引落月ごとに比較する。
// 支払延期の処理中と引落日だけの変更では、見込みの手数料を維持する。
func CompareBills(before, after []Bill, postponing bool) []BillChange {
	prior := make(map[string]Bill, len(before))
	for _, b := range before {
		prior[b.Key()] = b
	}
	var changes []BillChange
	for _, b := range after {
		change := BillChange{After: b, Delta: b.Amount, Revision: BillRevision{First: true}}
		if old, ok := prior[b.Key()]; ok {
			allocationChanged := !old.SameBreakdown(b)
			corrected := old.Amount != b.Amount || old.Confirmed != b.Confirmed || allocationChanged
			if !corrected && old.Payment == b.Payment {
				continue
			}
			change.Before = &old
			change.Delta -= old.Amount
			change.Revision = BillRevision{Payment: old.Payment, Amount: old.Amount, Confirmed: old.Confirmed, AllocationChanged: allocationChanged}
			change.ReleaseFee = corrected && !postponing
		}
		changes = append(changes, change)
	}
	return changes
}
