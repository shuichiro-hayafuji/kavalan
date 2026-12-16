//go:build postgreschecks

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func database(t *testing.T, schema string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(t.Context(), "host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(context.Background()) })
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := c.Exec(t.Context(), "CREATE SCHEMA IF NOT EXISTS "+name+";SET search_path TO "+name); err != nil {
		t.Fatal(err)
	}
	return c
}

func run(t *testing.T, c *pgx.Conn, sql string, args ...any) {
	t.Helper()
	if _, err := c.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}
func scalar(t *testing.T, c *pgx.Conn, sql string) string {
	t.Helper()
	var v string
	if err := c.QueryRow(t.Context(), sql).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}
func TestUpgrade(t *testing.T) {
	ctx := t.Context()
	fresh, old := database(t, "fresh"), database(t, "upgrade")
	steps, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if err = apply(ctx, old, steps[:len(steps)-1]); err != nil {
		t.Fatal(err)
	}
	run(t, old, "INSERT INTO owners(id) VALUES($1)", owner)
	for _, c := range []*pgx.Conn{fresh, old} {
		if err = Migrate(ctx, c); err != nil {
			t.Fatal(err)
		}
		if err = Migrate(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	const shape = `SELECT string_agg(definition, E'\n' ORDER BY definition) FROM (
 SELECT table_name||':'||column_name||':'||data_type||':'||is_nullable||':'||coalesce(generation_expression,'')||':'||coalesce(column_default,'') AS definition FROM information_schema.columns WHERE table_schema=current_schema()
 UNION ALL SELECT conrelid::regclass::text||':'||pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace=current_schema()::regnamespace
 UNION ALL SELECT version||':'||name||':'||encode(digest,'hex') FROM schema_migrations
 ) definitions`
	if scalar(t, fresh, shape) != scalar(t, old, shape) || scalar(t, old, "SELECT count(*)::text FROM owners") != "1" {
		t.Fatal("upgrade mismatch")
	}
	if err := apply(ctx, old, steps[:1]); !errors.Is(err, ErrHistory) {
		t.Fatal(err)
	}
	run(t, old, "UPDATE schema_migrations SET digest=decode(repeat('00',32),'hex') WHERE version=1")
	if err = Migrate(ctx, old); !errors.Is(err, ErrHistory) {
		t.Fatal(err)
	}
}
func TestMigrationRollback(t *testing.T) {
	c := database(t, "rollback_check")
	steps, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if err = apply(t.Context(), c, steps[:1]); err != nil {
		t.Fatal(err)
	}
	broken := append(steps, migration{name: "broken", sql: "SELECT 1/0"})
	var failure *pgconn.PgError
	if err = apply(t.Context(), c, broken); !errors.As(err, &failure) || failure.Code != "22012" {
		t.Fatalf("expected division by zero, got %v", err)
	}
	if scalar(t, c, "SELECT count(*)::text FROM schema_migrations") != "1" || scalar(t, c, "SELECT coalesce(to_regclass('records')::text,'absent')") != "absent" {
		t.Fatal("partial migration")
	}
	if err = Migrate(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

const owner = "00000000-0000-4000-8000-000000000001"
const other = "00000000-0000-4000-8000-000000000002"
const insertRecord = "INSERT INTO records(owner_id,revision,operation_id,payload) VALUES($1,$2,$3,'{}')"

func TestCompetingWrites(t *testing.T) {
	ctx := t.Context()
	a, b := database(t, "race_check"), database(t, "race_check")
	results := make(chan error, 2)
	for _, c := range []*pgx.Conn{a, b} {
		go func() { results <- Migrate(ctx, c) }()
	}
	if x, y := <-results, <-results; x != nil || y != nil {
		t.Fatal(x, y)
	}
	reject := func(code string, err error) {
		t.Helper()
		var p *pgconn.PgError
		if !errors.As(err, &p) || p.Code != code {
			t.Fatalf("want %s: %v", code, err)
		}
	}
	_, err := a.Exec(ctx, insertRecord, owner, 1, nil)
	reject("23503", err)
	run(t, a, "INSERT INTO owners(id) VALUES($1),($2)", owner, other)
	run(t, a, insertRecord, owner, 1, nil)
	for i, c := range []*pgx.Conn{a, b} {
		go func() { _, e := c.Exec(ctx, insertRecord, owner, 2, []string{"one", "two"}[i]); results <- e }()
	}
	x, y := <-results, <-results
	if x == nil {
		x, y = y, x
	}
	if y != nil {
		t.Fatal(x, y)
	}
	reject("23505", x)
	op := scalar(t, a, "SELECT operation_id FROM records WHERE revision=2")
	_, err = a.Exec(ctx, insertRecord, owner, 3, op)
	reject("23505", err)
	_, err = a.Exec(ctx, insertRecord, other, 2, op)
	reject("23503", err)
	_, err = a.Exec(ctx, insertRecord, owner, 3, nil)
	reject("23514", err)
	_, err = a.Exec(ctx, insertRecord, owner, 3, "  ")
	reject("23514", err)
	run(t, a, insertRecord, other, 1, nil)
	run(t, a, insertRecord, other, 2, op)
}
