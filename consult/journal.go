package consult

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Journal はローカルで復元手順を検証するための追記専用記録。
// 1利用者・1書込プロセスを前提とする。保存するのは本人が確定した版だけ。
type journal struct {
	primary, backup string
	sequence        int
	previous        string
	interrupted     bool
}

type entry struct {
	Statement *StatementReceipt `json:",omitempty"`
	Day       *DayChange        `json:",omitempty"`
	Format    int
	Sequence  int
	Previous  string
	State     Snapshot
	Decisions map[string]bool
	Links     map[string]string
	Import    *ConfirmImport
	Choice    *Choice
	Response  json.RawMessage
}

var ErrRecovery = errors.New("保存記録を照合できません。復元状態を確認してください")

func fileName(i int) string  { return fmt.Sprintf("%012d.kavalan", i) }
func sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// ファイル全体を同期してから、未使用の連番にだけ公開する。
func put(dir string, seq int, data []byte) error {
	f, err := os.CreateTemp(dir, ".staging-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Link(f.Name(), filepath.Join(dir, fileName(seq))); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func (j *journal) save(e entry) error {
	if j == nil {
		return nil
	}
	if j.interrupted {
		return ErrRecovery
	}
	e.Format = 1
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
		if put(dir, e.Sequence, sealed) != nil {
			// 復元側だけに記録がある可能性がある。同じ連番を再利用しない。
			j.interrupted = true
			return ErrRecovery
		}
	}
	j.sequence = e.Sequence
	j.previous = digest
	return nil
}

func records(dir string) (int, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".staging-") {
			continue
		}
		n++
		if f.Name() != fileName(n) || !f.Type().IsRegular() {
			return 0, ErrRecovery
		}
	}
	return n, nil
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
		if l.PhotoID != "" && b.daily.originals[l.PhotoID] == nil {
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
	a, err := os.Lstat(primary)
	if err != nil {
		return nil, err
	}
	z, err := os.Lstat(backup)
	if err != nil {
		return nil, err
	}
	if !a.IsDir() || !z.IsDir() || os.SameFile(a, z) || a.Mode().Perm()&0077 != 0 || z.Mode().Perm()&0077 != 0 {
		return nil, ErrRecovery
	}
	n, err := records(primary)
	if err != nil {
		return nil, err
	}
	total, err := records(backup)
	if err != nil || n > total {
		return nil, ErrRecovery
	}
	j := &journal{primary: primary, backup: backup}
	if total == 0 {
		b, err := NewBook(initial)
		if err != nil {
			return nil, err
		}
		if err = j.save(entry{State: b.state}); err != nil {
			return nil, err
		}
		b.journal = j
		return b, nil
	}
	return replayJournal(j, n, total)
}

// 主系の指定がなければ復元用の内容を読み取るだけで、ファイルを作成しない。
func replayJournal(j *journal, n, total int) (*Book, error) {
	b := &Book{journal: j, threads: map[string]*Thread{}, completed: map[string]receipt{}, imports: map[string]importReceipt{}}
	for i := 1; i <= total; i++ {
		sealed, err := os.ReadFile(filepath.Join(j.backup, fileName(i)))
		if err != nil {
			return nil, err
		}
		hash, data, found := bytes.Cut(sealed, []byte("\n"))
		var e entry
		if !found || sum(data) != string(hash) || json.Unmarshal(data, &e) != nil || e.Format != 1 || e.Sequence != i || e.Previous != j.previous || b.replay(e) != nil {
			return nil, ErrRecovery
		}
		if i <= n {
			existing, err := os.ReadFile(filepath.Join(j.primary, fileName(i)))
			if err != nil || !bytes.Equal(existing, sealed) {
				return nil, ErrRecovery
			}
		} else if j.primary != "" && put(j.primary, i, sealed) != nil {
			return nil, ErrRecovery
		}
		j.previous = string(hash)
		j.sequence = i
	}
	return b, nil
}
