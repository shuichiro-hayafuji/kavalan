// ローカルの隔離DBでのみ使う。接続先は専用のUnixソケットに固定する。
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

const socket = "/var/run/postgresql"

type database struct{ name, user string }

func (db database) pg(ctx context.Context, tool string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = []string{"PGHOST=" + socket, "PGUSER=" + db.user, "PATH=/usr/local/bin:/usr/bin:/bin"}
	return cmd
}

func (db database) snapshot(ctx context.Context, run func(pgx.Tx) error) error {
	return db.transaction(ctx, pgx.ReadOnly, run)
}

func (db database) transaction(ctx context.Context, mode pgx.TxAccessMode, run func(pgx.Tx) error) error {
	conn, err := pgx.Connect(ctx, "host="+socket+" user="+db.user+" dbname="+db.name+" timezone=UTC sslmode=disable")
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: mode}, run)
}

// 同じスナップショット内で、全テーブルの各行を主キー順に照合する。
func inventory(ctx context.Context, tx pgx.Tx) (recovery.Inventory, error) {
	inv := recovery.Inventory{Photos: map[string]recovery.Digest{}}
	h := sha256.New()
	var tables int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname='public'").Scan(&tables); err != nil || tables != 5 {
		return inv, recovery.ErrRecords
	}
	for _, spec := range [][2]string{{"schema_migrations", "version"}, {"owners", "id"}, {"records", "owner_id,revision"}, {"record_photos", "owner_id,revision"}, {"consultations", "owner_id,thread_id COLLATE \"C\""}} {
		fmt.Fprintln(h, spec[0])
		rows, err := tx.Query(ctx, "SELECT sha256(convert_to(to_jsonb(t)::text,'UTF8')) FROM public."+spec[0]+" t ORDER BY "+spec[1])
		if err != nil {
			return inv, err
		}
		for rows.Next() {
			var digest []byte
			if err := rows.Scan(&digest); err != nil {
				rows.Close()
				return inv, err
			}
			h.Write(digest)
			inv.Count++
		}
		if err := rows.Err(); err != nil {
			return inv, err
		}
	}
	copy(inv.Rows[:], h.Sum(nil))
	rows, err := tx.Query(ctx, `SELECT owner_id::text||'/'||revision::text,payload->>'PhotoDigest' FROM records
 FULL JOIN record_photos USING(owner_id,revision) WHERE original IS NOT NULL OR payload ? 'PhotoDigest'`)
	if err != nil {
		return inv, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		if rows.Scan(&id, &raw) != nil {
			return inv, recovery.ErrPhoto
		}
		d, err := hex.DecodeString(raw)
		if err != nil || len(d) != 32 {
			return inv, recovery.ErrPhoto
		}
		inv.Photos[id] = recovery.Digest(d)
	}
	return inv, rows.Err()
}

func photos(ctx context.Context, tx pgx.Tx) recovery.OpenPhoto {
	return func(id string, _ recovery.Digest) (io.ReadCloser, error) {
		owner, rev, _ := strings.Cut(id, "/")
		var data []byte
		err := tx.QueryRow(ctx, "SELECT original FROM record_photos WHERE owner_id=$1 AND revision=$2::text::bigint", owner, rev).Scan(&data)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}
}

func (db database) capture(ctx context.Context) (recovery.Point, error) {
	var p recovery.Point
	err := db.snapshot(ctx, func(tx pgx.Tx) error {
		started := time.Now()
		if _, err := priorGeneration(store, proof, started, nil); err != nil {
			return err
		}
		var token string
		if err := tx.QueryRow(ctx, "SELECT pg_export_snapshot()").Scan(&token); err != nil {
			return err
		}
		inv, err := inventory(ctx, tx)
		if err != nil {
			return err
		}
		f, err := os.CreateTemp(store, ".dump-")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		defer f.Close()
		hash := sha256.New()
		cmd := db.pg(ctx, "pg_dump", "--format=custom", "--snapshot="+token, db.name)
		cmd.Stdout = io.MultiWriter(f, hash)
		if cmd.Run() != nil || f.Sync() != nil || f.Close() != nil {
			return recovery.ErrDump
		}
		d := recovery.Digest(hash.Sum(nil))
		path := dumpPath(d)
		if err := os.Link(f.Name(), path); err != nil && !os.IsExist(err) {
			return err
		}
		file, err := openPrivate(path)
		if err != nil {
			return err
		}
		defer file.Close()
		p, err = recovery.Seal(started, inv, d, file, photos(ctx, tx), time.Now)
		return err
	})
	if err != nil {
		return recovery.Point{}, err
	}
	return p, publish(p)
}

// 新規DBの作成に失敗したら、既存の復元先には一切書き込まない。
func restore(ctx context.Context, p recovery.Point, incident time.Time) error {
	f, err := openPrivate(dumpPath(p.Dump))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := p.CheckArchive(incident, f); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	db := database{"restored", "postgres"}
	if err := db.pg(ctx, "createdb", db.name).Run(); err != nil {
		return err
	}
	cmd := db.pg(ctx, "pg_restore", "--single-transaction", "--exit-on-error", "--dbname="+db.name)
	cmd.Stdin = f
	if err := cmd.Run(); err != nil {
		return err
	}
	return db.transaction(ctx, pgx.ReadWrite, func(tx pgx.Tx) error {
		inv, err := inventory(ctx, tx)
		if err != nil {
			return err
		}
		if err := p.CheckRestored(inv, photos(ctx, tx)); err != nil {
			return err
		}
		// 元の復元点との全件照合が終わった後、隔離した復元先だけを更新する。
		return reconcileQueues(ctx, tx)
	})
}

func reconcileQueues(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, "SELECT id::text, queue_data FROM public.owners WHERE queue_revision > 0 FOR UPDATE")
	if err != nil {
		return err
	}
	defer rows.Close()
	pending := map[string][]byte{}
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		data, err := msgraph.PrepareRestoredQueue(raw)
		if err != nil {
			return err
		}
		if data != nil {
			pending[id] = data
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for id, data := range pending {
		tag, err := tx.Exec(ctx, "UPDATE public.owners SET queue_data=$2,queue_revision=queue_revision+1 WHERE id=$1", id, data)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return recovery.ErrRecords
		}
	}
	return nil
}
