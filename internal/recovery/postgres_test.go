//go:build recoverychecks

package recovery

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

func (db *database) inventory(t *testing.T, snapshot string) Inventory {
	query := func(q string) string {
		if snapshot == "" {
			return db.sql(t, q)
		}
		sql := "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; SET TRANSACTION SNAPSHOT '" + snapshot + "'; " + q + "; COMMIT;"
		return strings.TrimSpace(string(docker(t, nil, "exec", db.id, "psql", "-U", "postgres", "-qAt", "-v", "ON_ERROR_STOP=1", "-c", sql)))
	}
	rows := query("SELECT row_to_json(r) FROM receipts r ORDER BY id")
	photos := map[string]Digest{}
	for _, line := range strings.Split(query("SELECT DISTINCT p.id,p.checksum FROM photos p JOIN receipts r ON r.photo=p.id ORDER BY p.id"), "\n") {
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

// エクスポート元を閉じると別接続から同じスナップショットを使えなくなる。
func (db *database) withSnapshot(t *testing.T, use func(string)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", db.id, "psql", "-qAt", "-U", "postgres", "-v", "ON_ERROR_STOP=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		input.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()
	if _, err = io.WriteString(input, "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; SELECT pg_export_snapshot();\n"); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() || !regexp.MustCompile(`^[A-Fa-f0-9]+-[A-Fa-f0-9]+-[0-9]+$`).MatchString(scanner.Text()) {
		t.Fatal("export snapshot", scanner.Err())
	}
	use(scanner.Text())
}

func TestSeparateRestore(t *testing.T) {
	if os.Getenv("DOCKER_HOST") != "" || !bytes.HasPrefix(docker(t, nil, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}"), []byte("unix://")) {
		t.Fatal("ローカルDockerが必要です")
	}
	if args := flag.Args(); len(args) > 0 {
		if len(args) != 2 {
			t.Fatal("restore arguments")
		}
		key, err := hex.DecodeString(args[1])
		if err != nil || len(key) != sha256.Size {
			t.Fatal("digest")
		}
		restoreInWorker(t, args[0], Digest(key))
		return
	}
	db := start(t)
	store := privateStore(t)
	photoPath := func(hash Digest) string { return filepath.Join(store, fmt.Sprintf("%x", hash)) }
	open := func(_ string, hash Digest) (io.ReadCloser, error) { return os.Open(photoPath(hash)) }
	save := func(data []byte) {
		if err := os.WriteFile(photoPath(sha256.Sum256(data)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	db.sql(t, "CREATE TABLE photos(id text PRIMARY KEY,checksum text NOT NULL); CREATE TABLE receipts(id int PRIMARY KEY, revision int, photo text REFERENCES photos)")
	for i := 0; i < 2; i++ {
		data, e := os.ReadFile(fmt.Sprintf("../../ios/Checks/receipt-trial/%d.png", i))
		if e != nil {
			t.Fatal(e)
		}
		name := fmt.Sprintf("sample%d", i)
		save(data)
		db.sql(t, fmt.Sprintf("INSERT INTO photos VALUES ('%s','%x'); INSERT INTO receipts VALUES (%d,1,'%s')", name, sha256.Sum256(data), i, name))
	}
	db.sql(t, "UPDATE receipts SET revision=2 WHERE id=1")
	original := db.inventory(t, "")
	replacement, err := os.ReadFile("../../ios/Checks/receipt-trial/2.png")
	if err != nil {
		t.Fatal(err)
	}
	save(replacement)
	var watch Watch
	// 初回に退避先が利用できず、15分後の再試行で実際のダンプを作る。
	unavailable := time.Now().Add(-15 * time.Minute)
	ran, err := watch.Tick(t.Context(), func() time.Time { return unavailable }, func(context.Context) (Point, error) { return Point{}, ErrDump })
	if !ran || err != ErrDump || !watch.Status(unavailable).Missing {
		t.Fatal("first failure")
	}
	var id Digest
	var point Point
	ran, err = watch.Tick(t.Context(), time.Now, func(context.Context) (Point, error) {
		var before, current Inventory
		var dump []byte
		captured := time.Now()
		db.withSnapshot(t, func(snapshot string) {
			// 別接続で訂正と写真の差し替えを確定した後に一覧を取得する。
			db.sql(t, fmt.Sprintf("UPDATE receipts SET revision=3 WHERE id=1; UPDATE photos SET checksum='%x' WHERE id='sample0'", sha256.Sum256(replacement)))
			before = db.inventory(t, snapshot)
			if before.Rows != original.Rows || before.Photos["sample0"] != original.Photos["sample0"] {
				t.Fatal("inconsistent snapshot")
			}
			db.sql(t, "INSERT INTO receipts VALUES(2,1,NULL)")
			current = db.inventory(t, "")
			if current.Count != 3 || current.Photos["sample0"] != sha256.Sum256(replacement) {
				t.Fatal("concurrent write")
			}
			dump = docker(t, nil, "exec", db.id, "pg_dump", "-U", "postgres", "-Fc", "--snapshot="+snapshot, "postgres")
		})
		// DBの読み取りを終えてから、保管先のダンプと画像を照合する。
		archive := filepath.Join(store, "db.dump")
		if err := os.WriteFile(archive, dump, 0600); err != nil {
			t.Fatal(err)
		}
		stored, err := os.ReadFile(archive)
		if err != nil {
			t.Fatal(err)
		}
		point, err = Seal(captured, before, sha256.Sum256(dump), bytes.NewReader(stored), open, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		if err = point.CheckRestored(current, open); err != ErrRecords {
			t.Fatal("new data accepted", err)
		}
		id, err = point.SaveManifest(store)
		return point, err
	})
	if !ran || err != nil || !watch.Status(time.Now()).Captured.Equal(point.Captured) {
		t.Fatal("retry", err)
	}
	db.stop(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSeparateRestore$", "-test.v", "--", store, fmt.Sprintf("%x", id))
	output, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("rows=2 photos=2")) {
		t.Fatalf("restore worker: %v %s", err, output)
	}
	t.Log(string(output))
	path := photoPath(original.Photos["sample0"])
	if err := os.WriteFile(path, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if point.CheckRestored(original, open) != ErrPhoto {
		t.Fatal("substitution")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if point.CheckRestored(original, open) != ErrPhoto {
		t.Fatal("missing photo")
	}
}

func restoreInWorker(t *testing.T, store string, id Digest) {
	point, err := LoadManifest(store, id)
	if err != nil {
		t.Fatal(err)
	}
	open := func(_ string, hash Digest) (io.ReadCloser, error) {
		return os.Open(filepath.Join(store, fmt.Sprintf("%x", hash)))
	}
	started := time.Now()
	dump, err := os.ReadFile(filepath.Join(store, "db.dump"))
	if err != nil {
		t.Fatal(err)
	}
	if err := point.CheckArchive(started, bytes.NewReader(dump)); err != nil {
		t.Fatal(err)
	}
	restored := start(t)
	docker(t, dump, "exec", "-i", restored.id, "pg_restore", "--single-transaction", "-U", "postgres", "-d", "postgres")
	got := restored.inventory(t, "")
	if got.Count != 2 || restored.sql(t, "SELECT revision FROM receipts WHERE id=1") != "2" {
		t.Fatal("wrong revision")
	}
	if err := point.CheckRestored(got, open); err != nil {
		t.Fatal(err)
	}
	t.Logf("rows=%d photos=%d restore=%s", got.Count, len(got.Photos), time.Since(started))
}
