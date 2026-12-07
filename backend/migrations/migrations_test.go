package migrations

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// These tests need no database. They guard the rule that every migration is
// reversible: it has an Up and a Down section, and Down drops what Up created.

func readAll(t *testing.T) map[string]string {
	t.Helper()
	files, err := fs.Glob(FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no migrations embedded")
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := fs.ReadFile(FS, f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	return out
}

// split returns the Up and Down sections of a goose migration.
func split(t *testing.T, name, sql string) (up, down string) {
	t.Helper()
	upAt := strings.Index(sql, "-- +goose Up")
	downAt := strings.Index(sql, "-- +goose Down")
	if upAt < 0 {
		t.Fatalf("%s: missing '-- +goose Up'", name)
	}
	if downAt < 0 {
		t.Fatalf("%s: missing '-- +goose Down' (every migration must be reversible)", name)
	}
	if downAt < upAt {
		t.Fatalf("%s: '-- +goose Down' must come after '-- +goose Up'", name)
	}
	return sql[upAt:downAt], sql[downAt:]
}

// stripComments removes SQL line comments so that words inside comments are
// not mistaken for statements.
func stripComments(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func TestEveryMigrationHasANonEmptyDownSection(t *testing.T) {
	for name, sql := range readAll(t) {
		_, down := split(t, name, sql)
		if strings.TrimSpace(stripComments(strings.TrimPrefix(down, "-- +goose Down"))) == "" {
			t.Errorf("%s: Down section is empty", name)
		}
	}
}

var (
	createRe = regexp.MustCompile(`(?is)\bCREATE\s+(?:UNIQUE\s+)?(TABLE|INDEX|EXTENSION|SEQUENCE|VIEW|TYPE)\s+(?:IF\s+NOT\s+EXISTS\s+)?("?[\w.]+"?)`)
	dropRe   = regexp.MustCompile(`(?is)\bDROP\s+(TABLE|INDEX|EXTENSION|SEQUENCE|VIEW|TYPE)\s+(?:IF\s+EXISTS\s+)?("?[\w.]+"?)`)
)

func TestDownDropsEverythingUpCreates(t *testing.T) {
	for name, sql := range readAll(t) {
		up, down := split(t, name, sql)
		up, down = stripComments(up), stripComments(down)

		dropped := map[string]bool{}
		for _, m := range dropRe.FindAllStringSubmatch(down, -1) {
			dropped[strings.ToUpper(m[1])+" "+strings.ToLower(strings.Trim(m[2], `"`))] = true
		}

		created := createRe.FindAllStringSubmatch(up, -1)
		if len(created) == 0 {
			t.Fatalf("%s: Up creates nothing the test recognises; extend createRe if that is intended", name)
		}
		for _, m := range created {
			key := strings.ToUpper(m[1]) + " " + strings.ToLower(strings.Trim(m[2], `"`))
			if !dropped[key] {
				t.Errorf("%s: Up creates %s but Down does not drop it", name, key)
			}
		}
	}
}

func TestDownDoesNotCascade(t *testing.T) {
	// CASCADE can silently delete objects that belong to someone else.
	for name, sql := range readAll(t) {
		_, down := split(t, name, sql)
		if regexp.MustCompile(`(?i)\bCASCADE\b`).MatchString(stripComments(down)) {
			t.Errorf("%s: Down must not use CASCADE", name)
		}
	}
}

func TestDownDropsInReverseDependencyOrder(t *testing.T) {
	// Indexes go before their table, the table before the extension its
	// indexes depend on.
	for name, sql := range readAll(t) {
		_, down := split(t, name, sql)
		down = stripComments(down)
		pos := func(re string) int {
			loc := regexp.MustCompile(`(?i)` + re).FindStringIndex(down)
			if loc == nil {
				return -1
			}
			return loc[0]
		}
		idx, tbl, ext := pos(`DROP\s+INDEX`), pos(`DROP\s+TABLE`), pos(`DROP\s+EXTENSION`)
		if idx >= 0 && tbl >= 0 && idx > tbl {
			t.Errorf("%s: drop indexes before their table", name)
		}
		if tbl >= 0 && ext >= 0 && tbl > ext {
			t.Errorf("%s: drop the table before the extension its index uses", name)
		}
	}
}

func TestMigrationFileNames(t *testing.T) {
	re := regexp.MustCompile(`^\d{5}_[a-z0-9_]+\.sql$`)
	for name := range readAll(t) {
		if !re.MatchString(name) {
			t.Errorf("%s: want NNNNN_snake_case.sql", name)
		}
	}
}
