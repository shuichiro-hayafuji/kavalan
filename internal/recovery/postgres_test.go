//go:build recoverychecks

package recovery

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
	"testing"
	"time"
)

// ローカルの専用コンテナだけを使い、DBのファイルは終了時に破棄する。
func docker(t *testing.T, in []byte, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = bytes.NewReader(in)
	var log bytes.Buffer
	cmd.Stderr = &log
	out, e := cmd.Output()
	if e != nil {
		t.Fatalf("docker %s: %v %s", args[0], e, log.String())
	}
	return out
}

type database struct{ id string }

func (db *database) stop(t *testing.T) {
	if db.id != "" {
		docker(t, nil, "stop", "-t", "5", db.id)
		db.id = ""
	}
}

func start(t *testing.T) *database {
	t.Helper()
	out := docker(t, nil, "run", "--pull=never", "--network=none", "--rm", "--detach", "--tmpfs", "/var/lib/postgresql/data:rw,size=192m", "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "postgres:16-alpine", "postgres", "-c", "listen_addresses=")
	db := &database{id: strings.TrimSpace(string(out))}
	t.Cleanup(func() { db.stop(t) })
	docker(t, nil, "exec", db.id, "sh", "-ec", `until [ "$(head -1 "$PGDATA/postmaster.pid" 2>/dev/null)" = 1 ] && pg_isready -U postgres; do sleep 0.2; done`)
	return db
}

func (db *database) sql(t *testing.T, q string) string {
	t.Helper()
	return strings.TrimSpace(string(docker(t, nil, "exec", db.id, "psql", "-U", "postgres", "-At", "-v", "ON_ERROR_STOP=1", "-c", q)))
}

func (db *database) inventory(t *testing.T) Inventory {
	rows := db.sql(t, "SELECT row_to_json(r) FROM receipts r ORDER BY id")
	photos := map[string]Digest{}
	for _, line := range strings.Split(db.sql(t, "SELECT DISTINCT p.id,p.checksum FROM photos p JOIN receipts r ON r.photo=p.id ORDER BY p.id"), "\n") {
		if line == "" {
			continue
		}
		name, checksum, ok := strings.Cut(line, "|")
		hash, err := hex.DecodeString(checksum)
		if !ok || err != nil || len(hash) != sha256.Size {
			t.Fatal("photo reference")
		}
		photos[name] = Digest(hash)
	}
	var count int64
	if rows != "" {
		count = int64(strings.Count(rows, "\n") + 1)
	}
	return Inventory{count, digest(rows), photos}
}

func TestSeparateRestore(t *testing.T) {
	if os.Getenv("DOCKER_HOST") != "" || !bytes.HasPrefix(docker(t, nil, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}"), []byte("unix://")) {
		t.Fatal("ローカルDockerが必要です")
	}
	db := start(t)
	photos := map[string][]byte{}
	db.sql(t, "CREATE TABLE photos(id text PRIMARY KEY,checksum text NOT NULL); CREATE TABLE receipts(id int PRIMARY KEY, revision int, photo text REFERENCES photos)")
	for i := 0; i < 2; i++ {
		data, e := os.ReadFile(fmt.Sprintf("../../ios/Checks/receipt-trial/%d.png", i))
		if e != nil {
			t.Fatal(e)
		}
		name := fmt.Sprintf("sample%d", i)
		photos[name] = data
		db.sql(t, fmt.Sprintf("INSERT INTO photos VALUES ('%s','%x'); INSERT INTO receipts VALUES (%d,1,'%s')", name, sha256.Sum256(data), i, name))
	}
	db.sql(t, "UPDATE receipts SET revision=2 WHERE id=1")
	captured := time.Now()
	// この試験では照合用の一覧とダンプの作成中に書き込まない。
	before := db.inventory(t)
	dump := docker(t, nil, "exec", db.id, "pg_dump", "-U", "postgres", "-Fc", "postgres")
	point := Point{captured, time.Now(), sha256.Sum256(dump), before}
	db.sql(t, "UPDATE receipts SET revision=3 WHERE id=1; INSERT INTO receipts VALUES(2,1,NULL)")
	if db.inventory(t).Count != 3 {
		t.Fatal("post-backup write")
	}
	db.stop(t)
	started := time.Now()
	if err := point.CheckArchive(started, bytes.NewReader(dump)); err != nil {
		t.Fatal(err)
	}
	restored := start(t)
	docker(t, dump, "exec", "-i", restored.id, "pg_restore", "--single-transaction", "-U", "postgres", "-d", "postgres")
	got := restored.inventory(t)
	if got.Count != 2 || restored.sql(t, "SELECT revision FROM receipts WHERE id=1") != "2" {
		t.Fatal("wrong revision")
	}
	open := func(id string) (io.ReadCloser, error) {
		data, ok := photos[id]
		if !ok {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	if err := point.CheckRestored(got, open); err != nil {
		t.Fatal(err)
	}
	t.Logf("rows=%d photos=%d restore=%s", got.Count, len(got.Photos), time.Since(started))
	photos["sample0"] = photos["sample1"]
	if point.CheckRestored(got, open) != ErrPhoto {
		t.Fatal("substitution")
	}
	delete(photos, "sample0")
	if point.CheckRestored(got, open) != ErrPhoto {
		t.Fatal("missing photo")
	}
}
