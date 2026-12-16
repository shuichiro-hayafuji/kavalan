package consult

import (
	"context"
	"encoding/json"
	"os"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// RecoveryPoint は書き込み停止中の照合用。金額・写真・個別の識別子は出力しない。
type RecoveryPoint struct {
	Format, Records, DayRevision                      int
	Facts, Budgets, Purchases, Meals, Weights, Photos int
	JournalSHA256, ContentSHA256                      string
}

func (b *Book) recoveryPoint(ctx context.Context) (RecoveryPoint, error) {
	s, d := b.state, b.daily
	cash, err := s.Cashflow()
	if err != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	photos := 0
	for _, refs := range d.photos {
		for _, ref := range refs {
			raw, err := b.readPhoto(ctx, ref.ID)
			if err != nil || raw == nil {
				return RecoveryPoint{}, ErrRecovery
			}
			photos++
		}
	}
	if photos != len(d.originals)+len(d.photoRecords) {
		return RecoveryPoint{}, ErrRecovery
	}
	// 保存時のハッシュ連鎖に加えて、再構築した記録と再計算した日別残高を照合する。
	data, err := json.Marshal(struct {
		Ledger            Snapshot
		Decisions         map[string]bool
		Links             map[string]string
		Weights           map[string]int
		Reflections       map[string]string
		Goals             map[string]HealthGoal
		Photos            map[string][]PhotoRef
		Required, Planned forecast.Report
	}{s, s.decisions, s.linked, d.weights, d.reflections, d.goals, d.photos, cash.Required, cash.Planned})
	if err != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	var n int
	var digest string
	if b.records != nil {
		n = b.records.revision
	} else if b.journal != nil {
		n, digest = b.journal.sequence, b.journal.previous
	} else {
		return RecoveryPoint{}, ErrRecovery
	}
	return RecoveryPoint{Format: 1, Records: n, DayRevision: d.revision,
		Facts: len(s.Facts), Budgets: len(s.Budgets), Purchases: len(s.Purchases), Meals: len(s.Food.Meals), Weights: len(d.weights), Photos: photos,
		JournalSHA256: digest, ContentSHA256: sum(data)}, nil
}

func inspectJournal(path string) (RecoveryPoint, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return RecoveryPoint{}, ErrRecovery
	}
	n, e := records(path)
	if e != nil || n == 0 {
		return RecoveryPoint{}, ErrRecovery
	}
	b, e := replayJournal(&journal{backup: path}, 0, n)
	if e != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	return b.recoveryPoint(context.Background())
}

// LocalCheckpoint は両方を独立に再生する。片側の不足を自動補完しない。
func LocalCheckpoint(primary, backup string) (RecoveryPoint, error) {
	a, e := os.Lstat(primary)
	if e != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	z, e := os.Lstat(backup)
	if e != nil || os.SameFile(a, z) {
		return RecoveryPoint{}, ErrRecovery
	}
	left, e := inspectJournal(primary)
	if e != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	right, e := inspectJournal(backup)
	if e != nil || left != right {
		return RecoveryPoint{}, ErrRecovery
	}
	return left, nil
}

// RestoreCheckpoint は保管済みの照合情報と一致した記録だけを空の主系に復元する。
// 途中で書き込みに失敗した場合は部分復元先を残し、新しい空ディレクトリで再試行する。
func RestoreCheckpoint(target, backup string, want RecoveryPoint) error {
	files, err := os.ReadDir(target)
	if err != nil || len(files) != 0 {
		return ErrRecovery
	}
	point, err := inspectJournal(backup)
	if err != nil || point != want {
		return ErrRecovery
	}
	if _, err := OpenLocalBook(target, backup, Snapshot{}); err != nil {
		return ErrRecovery
	}
	actual, err := LocalCheckpoint(target, backup)
	if err != nil || actual != want {
		return ErrRecovery
	}
	return nil
}

// RestoreWitnessed は全件の照合情報がそろったバックアップだけを空の主系へ復元する。
// 書き込み途中の1件を補完するのは元の環境での再起動時に限る。
func RestoreWitnessed(target, backup, witness string) (RecoveryPoint, error) {
	files, err := os.ReadDir(target)
	if err != nil || len(files) != 0 || witness == "" {
		return RecoveryPoint{}, ErrRecovery
	}
	total, err := records(backup)
	if err != nil || total == 0 {
		return RecoveryPoint{}, ErrRecovery
	}
	for _, dir := range []string{backup, witness} {
		info, e := os.Lstat(dir)
		if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return RecoveryPoint{}, ErrRecovery
		}
	}
	b, err := replayJournal(&journal{backup: backup, witness: witness}, 0, total)
	if err != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	want, err := b.recoveryPoint(context.Background())
	if err != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	if _, err := OpenWitnessedBook(target, backup, witness, Snapshot{}); err != nil {
		return RecoveryPoint{}, ErrRecovery
	}
	actual, err := LocalCheckpoint(target, backup)
	if err != nil || actual != want {
		return RecoveryPoint{}, ErrRecovery
	}
	return actual, nil
}
