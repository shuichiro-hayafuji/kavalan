package consult

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/shuichiro-hayafuji/kavalan/internal/localjournal"
)

// TransferLocal は停止中の原本と控えを読み取り専用で照合し、移行先の同一トランザクションで再生する。
func TransferLocal(ctx context.Context, primary, backup, witness string, dst RecordStore) (RecoveryPoint, error) {
	fail := RecoveryPoint{}
	want, err := LocalCheckpoint(primary, backup)
	if err != nil {
		return fail, err
	}
	format := 1
	if witness != "" {
		format = 2
		if localjournal.Independent(primary, backup, witness) != nil {
			return fail, ErrRecovery
		}
		if n, err := localjournal.Count(witness); err != nil || n != want.Records {
			return fail, ErrRecovery
		}
	}
	log := recordLog{store: dst}
	var previous string
	for i := 1; i <= want.Records; i++ {
		if err := ctx.Err(); err != nil {
			return fail, err
		}
		raw, err := localjournal.Read(primary, i)
		if err != nil {
			return fail, ErrRecovery
		}
		digest, data, ok := bytes.Cut(raw, []byte("\n"))
		var e entry
		if !ok || sum(data) != string(digest) || json.Unmarshal(data, &e) != nil || e.Sequence != i || e.Previous != previous {
			return fail, ErrRecovery
		}
		if e.Format != format || witness != "" && !matchesWitness(witness, i, string(digest)) {
			return fail, ErrRecovery
		}
		previous = string(digest)
		e.State.decisions, e.State.linked = e.Decisions, e.Links
		e.Previous = ""
		if err := log.append(ctx, e); err != nil {
			return fail, err
		}
	}
	if previous != want.JournalSHA256 {
		return fail, ErrRecovery
	}
	restored, err := OpenStoredBook(ctx, dst, nil)
	if err != nil {
		return fail, err
	}
	got, err := restored.recoveryPoint(ctx)
	if err != nil {
		return fail, err
	}
	latest, err := LocalCheckpoint(primary, backup)
	if err != nil || latest != want {
		return fail, ErrRecovery
	}
	if witness != "" {
		if n, err := localjournal.Count(witness); err != nil || n != want.Records {
			return fail, ErrRecovery
		}
	}
	// ファイルの連鎖は転送元の照合用。移行先は全版と写真を個別に照合する。
	want.JournalSHA256 = ""
	if got != want {
		return fail, ErrRecovery
	}
	return got, nil
}
