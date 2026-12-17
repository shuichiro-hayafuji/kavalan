package consult

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/shuichiro-hayafuji/kavalan/internal/localjournal"
)

// Journal はローカルで復元手順を検証するための追記専用記録。
// 1利用者・1書込プロセスを前提とする。保存するのは本人が確定した版だけ。
type journal struct {
	primary, backup string
	witness         string
	sequence        int
	previous        string
	interrupted     bool
}

type entry struct {
	PhotoDigest string            `json:",omitempty"`
	Statement   *StatementReceipt `json:",omitempty"`
	Day         *DayChange        `json:",omitempty"`
	Format      int
	Sequence    int
	Previous    string
	State       Snapshot
	Decisions   map[string]bool
	Links       map[string]string
	Import      *ConfirmImport
	Choice      *Choice
	Response    json.RawMessage
}

var ErrRecovery = localjournal.ErrInvalid

func sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// 保存先が途中で空のディレクトリに置き換わっても、連番を飛ばして成功にしない。
func (j *journal) tailMatches() bool {
	if j.witness != "" && !matchesWitness(j.witness, j.sequence, j.previous) {
		return false
	}
	for _, dir := range []string{j.primary, j.backup} {
		sealed, err := localjournal.Read(dir, j.sequence)
		if err != nil {
			return false
		}
		hash, data, ok := bytes.Cut(sealed, []byte("\n"))
		if !ok || string(hash) != j.previous || sum(data) != j.previous {
			return false
		}
	}
	return true
}

func (j *journal) save(e entry) error {
	if j == nil {
		return nil
	}
	if j.interrupted {
		return ErrRecovery
	}
	e.Format = 1
	if j.witness != "" {
		e.Format = 2
	}
	if j.sequence > 0 && !j.tailMatches() {
		j.interrupted = true
		return ErrRecovery
	}
	e.Sequence = j.sequence + 1
	e.Previous = j.previous
	e.Decisions = e.State.decisions
	e.Links = e.State.linked
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	digest := sum(data)
	sealed := append([]byte(digest+"\n"), data...)
	for _, dir := range []string{j.backup, j.primary} {
		if localjournal.Append(dir, e.Sequence, sealed) != nil {
			// 復元側だけに記録がある可能性がある。同じ連番を再利用しない。
			j.interrupted = true
			return ErrRecovery
		}
	}
	if j.witness != "" && localjournal.Append(j.witness, e.Sequence, []byte(digest)) != nil {
		j.interrupted = true
		return ErrRecovery
	}
	j.sequence = e.Sequence
	j.previous = digest
	return nil
}

func (b *Book) replay(e entry) error {
	if e.Day != nil {
		if e.Sequence <= 1 || e.State.Version != "" || e.Import != nil || e.Choice != nil || string(e.Response) != "null" {
			return ErrRecovery
		}
		_, err := b.saveDay(*e.Day, true)
		return err
	}
	s := e.State
	s.decisions = e.Decisions
	s.linked = e.Links
	if s.Version == "" || s.Version == b.state.Version {
		return ErrRecovery
	}
	for _, l := range s.Food.Lots {
		if l.PhotoID != "" && !b.daily.hasPhoto(l.PhotoID) {
			return ErrRecovery
		}
	}
	if _, err := s.Compare(nil); err != nil {
		return ErrRecovery
	}
	if r := e.Statement; r != nil && (e.Import == nil || len(r.Key) != 64 || r.Confirmed.IsZero() || r.Selected <= 0) {
		return ErrRecovery
	}
	if e.Sequence == 1 {
		if e.Import != nil || e.Choice != nil || string(e.Response) != "null" {
			return ErrRecovery
		}
	} else {
		var op, version, saved string
		switch {
		case e.Import != nil && e.Choice == nil:
			var r Imported
			if json.Unmarshal(e.Response, &r) != nil {
				return ErrRecovery
			}
			op, version, saved = e.Import.OperationID, e.Import.Version, r.Version
		case e.Choice != nil && e.Import == nil:
			var r Adoption
			if json.Unmarshal(e.Response, &r) != nil {
				return ErrRecovery
			}
			op, version, saved = e.Choice.OperationID, e.Choice.Version, r.Version
		default:
			return ErrRecovery
		}
		_, imported := b.imports[op]
		_, adopted := b.completed[op]
		if op == "" || imported || adopted || version != b.state.Version || saved != s.Version {
			return ErrRecovery
		}
		if e.Import != nil {
			b.rememberStatement(e.Statement)
			b.imports[op] = importReceipt{*e.Import, e.Response}
		} else {
			b.completed[op] = receipt{*e.Choice, e.Response}
		}
	}
	b.state = s
	return nil
}

// OpenLocalBook は独立した2つの空ディレクトリで開始するか、保存済みの家計を開く。
// 主系を新しい空ディレクトリにすれば、復元用の全記録を検証して再構築する。
func OpenLocalBook(primary, backup string, initial Snapshot) (*Book, error) {
	return openLocalBook(primary, backup, "", &initial)
}

// OpenWitnessedBook は独立した照合先への同期後に限り保存成功を返す。
// 旧形式の記録と混在させず、照合先の設定漏れで保護が外れるのを防ぐ。
func OpenWitnessedBook(primary, backup, witness string, initial Snapshot) (*Book, error) {
	if witness == "" {
		return nil, ErrRecovery
	}
	return openLocalBook(primary, backup, witness, &initial)
}

func matchesWitness(dir string, seq int, digest string) bool {
	data, err := localjournal.Read(dir, seq)
	return err == nil && string(data) == digest
}

// ResumeLocalBook は保存済みの家計だけを開く。全保存先が空なら新規作成せずに返す。
func ResumeLocalBook(primary, backup, witness string) (*Book, error) {
	return openLocalBook(primary, backup, witness, nil)
}

func openLocalBook(primary, backup, witness string, initial *Snapshot) (*Book, error) {
	if err := localjournal.Independent(primary, backup); err != nil {
		return nil, err
	}
	n, err := localjournal.Count(primary)
	if err != nil {
		return nil, err
	}
	total, err := localjournal.Count(backup)
	if err != nil || n > total {
		return nil, ErrRecovery
	}
	j := &journal{primary: primary, backup: backup, witness: witness}
	if witness != "" {
		if localjournal.Independent(primary, backup, witness) != nil {
			return nil, ErrRecovery
		}
	}
	if total == 0 {
		if witness != "" {
			if count, err := localjournal.Count(witness); err != nil || count != 0 {
				return nil, ErrRecovery
			}
		}
		if initial == nil {
			return nil, nil
		}
		b, err := NewBook(*initial)
		if err != nil {
			return nil, err
		}
		if err = j.save(entry{State: b.state}); err != nil {
			return nil, err
		}
		b.journal = j
		return b, nil
	}
	b, err := replayJournal(j, n, total)
	if err != nil {
		return nil, err
	}
	// 前回の同期失敗後に名前だけ見えている場合も、再送への成功応答前に同期する。
	for _, dir := range []string{backup, primary, witness} {
		if dir != "" && localjournal.Sync(dir) != nil {
			return nil, ErrRecovery
		}
	}
	return b, nil
}

// 主系の指定がなければ復元用の内容を読み取るだけで、ファイルを作成しない。
func replayJournal(j *journal, n, total int) (*Book, error) {
	b := &Book{journal: j, threads: map[string]*Thread{}, completed: map[string]receipt{}, imports: map[string]importReceipt{}}
	var witnessed, format int
	if j.witness != "" {
		count, err := localjournal.Count(j.witness)
		// 失敗後は書き込みを止めるため、途中で止まった操作は末尾の1件だけ。
		if err != nil || count > total || total-count > 1 {
			return nil, ErrRecovery
		}
		// 照合先にない末尾を補うには、前回の保存分までの主系が必要。
		if count != total && (j.primary == "" || n < count) {
			return nil, ErrRecovery
		}
		witnessed = count
	}
	var missing []string
	for i := 1; i <= total; i++ {
		sealed, err := localjournal.Read(j.backup, i)
		if err != nil {
			return nil, err
		}
		hash, data, found := bytes.Cut(sealed, []byte("\n"))
		var e entry
		if !found || sum(data) != string(hash) || json.Unmarshal(data, &e) != nil || e.Sequence != i || e.Previous != j.previous {
			return nil, ErrRecovery
		}
		if i == 1 {
			format = e.Format
			if format != 1 && format != 2 {
				return nil, ErrRecovery
			}
			if (j.primary != "" || j.witness != "") && (format == 2) != (j.witness != "") {
				return nil, ErrRecovery
			}
		}
		if e.Format != format || (i <= witnessed && !matchesWitness(j.witness, i, string(hash))) || b.replay(e) != nil {
			return nil, ErrRecovery
		}
		if i <= n {
			existing, err := localjournal.Read(j.primary, i)
			if err != nil || !bytes.Equal(existing, sealed) {
				return nil, ErrRecovery
			}
		} else if j.primary != "" {
			missing = append(missing, sum(sealed))
		}
		j.previous = string(hash)
		j.sequence = i
	}
	// 末尾を含む全件の検証が済むまで主系を変更しない。
	for k, want := range missing {
		seq := n + k + 1
		sealed, err := localjournal.Read(j.backup, seq)
		if err != nil || sum(sealed) != want || localjournal.Append(j.primary, seq, sealed) != nil {
			return nil, ErrRecovery
		}
	}
	if j.primary != "" && j.witness != "" && witnessed < total {
		if err := localjournal.Append(j.witness, total, []byte(j.previous)); err != nil {
			return nil, ErrRecovery
		}
	}
	return b, nil
}
