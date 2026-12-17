package consult

import (
	"context"
	"encoding/json"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

// RecordStore は認証済みの一人分だけを扱う。Append の false は版または操作IDの競合を示す。
// Loadのコールバックは写真原本を処理中だけ参照できる。後で使う場合は複製するか版から読み直す。
type RecordStore interface {
	Load(context.Context, func(int, string, []byte, []byte) error) error
	Append(context.Context, int, string, []byte, []byte) (bool, error)
}

// PhotoReader は同じ所有者の保存済み原本を版で取得する。
type PhotoReader interface {
	ReadPhoto(context.Context, int) ([]byte, error)
}

type recordLog struct {
	reader PhotoReader
	store  RecordStore
	// 新たな予算採用のみ回答順を照合する。確定済みの旧履歴の移行では設定しない。
	sessions SessionStore
	revision int
}

func (e entry) operation() string {
	switch {
	case e.Import != nil:
		return e.Import.OperationID
	case e.Choice != nil:
		return e.Choice.OperationID
	case e.Day != nil:
		return e.Day.OperationID
	}
	return ""
}

// OpenStoredBook は保存済みの家計を読み込む。初回作成時だけ初期値を指定する。
func OpenStoredBook(ctx context.Context, store RecordStore, initial *Snapshot) (*Book, error) {
	if store == nil {
		return nil, ErrRecovery
	}
	b := &Book{threads: map[string]*Thread{}, completed: map[string]receipt{}, imports: map[string]importReceipt{}, records: &recordLog{store: store}}
	b.sessions, _ = store.(SessionStore)
	b.records.sessions = b.sessions
	b.records.reader, _ = store.(PhotoReader)
	err := store.Load(ctx, func(n int, operation string, data, photo []byte) error {
		var e entry
		if n != b.records.revision+1 || json.Unmarshal(data, &e) != nil || e.Sequence != n || e.Format != 1 || e.operation() != operation || e.Day != nil && e.Day.Photo != nil {
			return ErrRecovery
		}
		if e.PhotoDigest != "" || photo != nil {
			if e.Day == nil || len(photo) == 0 || sum(photo) != e.PhotoDigest {
				return ErrRecovery
			}
			e.Day.Photo = photo
		}
		b.records.revision = n
		if b.replay(e) != nil {
			return ErrRecovery
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if b.records.revision != 0 {
		return b, nil
	}
	if initial == nil {
		return nil, ErrRecovery
	}
	if _, err = initial.Compare(nil); err != nil {
		return nil, err
	}
	s := clone(*initial)
	first := entry{State: s, Sequence: 1, Decisions: s.decisions, Links: s.linked, Response: json.RawMessage("null")}
	if err = b.replay(first); err != nil {
		return nil, err
	}
	if err = b.records.append(ctx, first); err != nil {
		return nil, err
	}
	return b, nil
}

func (log *recordLog) append(ctx context.Context, e entry) error {
	e.Sequence = log.revision + 1
	e.Format = 1
	e.Decisions, e.Links = e.State.decisions, e.State.linked
	var photo []byte
	if e.Day != nil && e.Day.Photo != nil {
		day := *e.Day
		photo = day.Photo
		e.PhotoDigest = sum(photo)
		day.Photo = nil
		e.Day = &day
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	var ok bool
	if e.Choice != nil && log.sessions != nil {
		ok, err = log.sessions.AppendAdoption(ctx, e.Sequence, application.Choice(*e.Choice), data)
	} else {
		ok, err = log.store.Append(ctx, e.Sequence, e.operation(), data, photo)
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrStale
	}
	log.revision = e.Sequence
	return nil
}

func (b *Book) saveRecord(e entry) error {
	if b.records == nil {
		return b.journal.save(e)
	}
	// 既存の同期保存と同じく、ロックを保持して確定まで待つ。DB待機には上限を設ける。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return b.records.append(ctx, e)
}
