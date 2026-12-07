package migrate_test

// Integration tests for rolling migrations back. They need TEST_DATABASE_URL
// (see internal/store/store_integration_test.go) and a role allowed to run
// CREATE DATABASE, because rolling back drops the notes table: each test runs
// in its own throw-away database so it can never touch your development data.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Arnab-cloud/kosh/backend/internal/migrate"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// scratchDB creates an empty database and returns its connection string. The
// database is dropped when the test ends.
func scratchDB(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	var b [6]byte
	_, _ = rand.Read(b[:])
	name := "kosh_migtest_" + hex.EncodeToString(b[:])
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		_ = admin.Close(ctx)
		t.Skipf("cannot create a scratch database (needs CREATEDB): %v", err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = admin.Exec(c, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
		_ = admin.Close(c)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// objects reports which of the schema objects created by the migrations exist.
type objects struct{ table, titleIdx, updatedIdx, extension, rls bool }

func inspect(t *testing.T, dbURL string) objects {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	var o objects
	exists := func(sql string) bool {
		var b bool
		if err := conn.QueryRow(ctx, sql).Scan(&b); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return b
	}
	o.table = exists(`SELECT to_regclass('public.notes') IS NOT NULL`)
	o.titleIdx = exists(`SELECT to_regclass('public.notes_title_trgm_idx') IS NOT NULL`)
	o.updatedIdx = exists(`SELECT to_regclass('public.notes_updated_at_idx') IS NOT NULL`)
	o.extension = exists(`SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm')`)
	if o.table {
		o.rls = exists(`SELECT relrowsecurity FROM pg_class WHERE oid = 'public.notes'::regclass`)
	}
	return o
}

func TestUpThenDownRemovesEverythingUpCreated(t *testing.T) {
	dbURL := scratchDB(t)
	ctx := context.Background()

	if got := inspect(t, dbURL); got != (objects{}) {
		t.Fatalf("scratch database is not empty: %+v", got)
	}

	if err := migrate.Up(ctx, dbURL, quiet); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if got, want := inspect(t, dbURL), (objects{true, true, true, true, true}); got != want {
		t.Fatalf("after Up: %+v, want %+v", got, want)
	}

	if err := migrate.Down(ctx, dbURL, quiet); err != nil {
		t.Fatalf("Down: %v", err)
	}
	if got := inspect(t, dbURL); got != (objects{}) {
		t.Errorf("after Down the schema is not back to empty: %+v", got)
	}
}

func TestDownThenUpAgain(t *testing.T) {
	dbURL := scratchDB(t)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if err := migrate.Up(ctx, dbURL, quiet); err != nil {
			t.Fatalf("round %d Up: %v", i, err)
		}
		if err := migrate.Down(ctx, dbURL, quiet); err != nil {
			t.Fatalf("round %d Down: %v", i, err)
		}
	}
	if err := migrate.Up(ctx, dbURL, quiet); err != nil {
		t.Fatalf("final Up: %v", err)
	}
	if got, want := inspect(t, dbURL), (objects{true, true, true, true, true}); got != want {
		t.Errorf("after repeated Up/Down/Up: %+v, want %+v", got, want)
	}
}

func TestDownDiscardsNotes(t *testing.T) {
	dbURL := scratchDB(t)
	ctx := context.Background()
	if err := migrate.Up(ctx, dbURL, quiet); err != nil {
		t.Fatal(err)
	}

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO notes (id, title) VALUES ('0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60', 'x')`); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(ctx)

	if err := migrate.Down(ctx, dbURL, quiet); err != nil {
		t.Fatal(err)
	}
	if err := migrate.Up(ctx, dbURL, quiet); err != nil {
		t.Fatal(err)
	}

	conn, err = pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var n int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM notes`).Scan(&n); err != nil || n != 0 {
		t.Errorf("a rolled-back and re-applied schema should be empty: n=%d err=%v", n, err)
	}
}

func TestDownWithNothingAppliedIsANoOp(t *testing.T) {
	dbURL := scratchDB(t)
	if err := migrate.Down(context.Background(), dbURL, quiet); err != nil {
		t.Errorf("Down on an empty database should not fail: %v", err)
	}
	if err := migrate.Reset(context.Background(), dbURL, quiet); err != nil {
		t.Errorf("Reset on an empty database should not fail: %v", err)
	}
}

func TestResetRollsBackEverything(t *testing.T) {
	dbURL := scratchDB(t)
	ctx := context.Background()
	if err := migrate.Up(ctx, dbURL, quiet); err != nil {
		t.Fatal(err)
	}
	if err := migrate.Reset(ctx, dbURL, quiet); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if got := inspect(t, dbURL); got != (objects{}) {
		t.Errorf("after Reset: %+v", got)
	}
}

func TestStatus(t *testing.T) {
	dbURL := scratchDB(t)
	ctx := context.Background()

	status := func() string {
		var buf bytes.Buffer
		if err := migrate.Status(ctx, dbURL, &buf); err != nil {
			t.Fatalf("Status: %v", err)
		}
		return buf.String()
	}

	if out := status(); !strings.Contains(out, "00001_create_notes.sql") || !strings.Contains(out, "pending") {
		t.Errorf("before Up, want a pending 00001 line, got:\n%s", out)
	}
	if err := migrate.Up(ctx, dbURL, quiet); err != nil {
		t.Fatal(err)
	}
	if out := status(); !strings.Contains(out, "applied") || strings.Contains(out, "pending") {
		t.Errorf("after Up, want applied and nothing pending, got:\n%s", out)
	}
	if err := migrate.Down(ctx, dbURL, quiet); err != nil {
		t.Fatal(err)
	}
	if out := status(); !strings.Contains(out, "pending") {
		t.Errorf("after Down, want pending again, got:\n%s", out)
	}
}
