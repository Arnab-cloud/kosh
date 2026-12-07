package store_test

// Integration tests against a real Postgres. They are skipped unless
// TEST_DATABASE_URL is set, for example:
//
//	task db:up
//	TEST_DATABASE_URL=postgres://kosh:kosh@localhost:5432/kosh?sslmode=disable go test ./internal/store/...
//
// The tests apply the embedded migrations, then use unique titles per run so
// they never depend on rows that were already there. They do leave their own
// rows behind; run `task db:reset` to wipe the local database afterwards.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Arnab-cloud/kosh/backend/internal/ids"
	"github.com/Arnab-cloud/kosh/backend/internal/migrate"
	"github.com/Arnab-cloud/kosh/backend/internal/note"
	"github.com/Arnab-cloud/kosh/backend/internal/store"
)

func setup(t *testing.T) (*store.Store, *pgxpool.Pool) {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := migrate.Up(ctx, url, logger); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return store.New(pool), pool
}

// uniq returns a marker unique to this test run, used inside titles so list and
// search assertions only look at rows created by this test.
func uniq(t *testing.T) string {
	t.Helper()
	id, err := ids.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(id[24:], "-", "") // 12 random hex chars
}

func create(t *testing.T, s *store.Store, title, body string) string {
	t.Helper()
	id, err := ids.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Create(context.Background(), id, title, body); err != nil {
		t.Fatalf("Create(%q): %v", title, err)
	}
	return id
}

func TestSchema(t *testing.T) {
	_, pool := setup(t)
	ctx := context.Background()

	var ext bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm')`).Scan(&ext); err != nil {
		t.Fatal(err)
	}
	if !ext {
		t.Error("pg_trgm extension is not installed")
	}

	wantIndexes := map[string]string{
		"notes_title_trgm_idx": "gin",
		"notes_updated_at_idx": "btree",
	}
	for name, method := range wantIndexes {
		var def string
		err := pool.QueryRow(ctx,
			`SELECT indexdef FROM pg_indexes WHERE tablename = 'notes' AND indexname = $1`, name,
		).Scan(&def)
		if err != nil {
			t.Errorf("index %s: %v", name, err)
			continue
		}
		if !strings.Contains(def, "USING "+method) {
			t.Errorf("index %s should use %s, got: %s", name, method, def)
		}
	}

	var def string
	if err := pool.QueryRow(ctx,
		`SELECT indexdef FROM pg_indexes WHERE indexname = 'notes_title_trgm_idx'`).Scan(&def); err == nil {
		if !strings.Contains(def, "gin_trgm_ops") {
			t.Errorf("title index must use gin_trgm_ops, got: %s", def)
		}
	}

	var rls bool
	if err := pool.QueryRow(ctx, `SELECT relrowsecurity FROM pg_class WHERE relname = 'notes'`).Scan(&rls); err != nil {
		t.Fatal(err)
	}
	if !rls {
		t.Error("row level security should be enabled on notes")
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	for i := 0; i < 2; i++ {
		if err := migrate.Up(context.Background(), url, logger); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
}

func TestPing(t *testing.T) {
	s, _ := setup(t)
	if err := s.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestCreateGetRoundTrip(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()

	title := "Round trip " + uniq(t)
	body := "# Heading\n\nSome *markdown* with unicode: 日本語 🚀\n"
	id := create(t, s, title, body)

	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != id {
		t.Errorf("ID = %q, want %q", got.ID, id)
	}
	if got.Title != title || got.Body != body {
		t.Errorf("content mismatch: %+v", got)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Errorf("timestamps not set: %+v", got)
	}
	if time.Since(got.CreatedAt) > time.Minute || time.Since(got.CreatedAt) < -time.Minute {
		t.Errorf("createdAt %v is not close to now", got.CreatedAt)
	}
}

func TestCreateDefaultsEmptyBody(t *testing.T) {
	s, _ := setup(t)
	id := create(t, s, "No body "+uniq(t), "")
	got, err := s.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != "" {
		t.Errorf("body = %q, want empty", got.Body)
	}
}

func TestCreateDuplicateIDFails(t *testing.T) {
	s, _ := setup(t)
	id := create(t, s, "Dup "+uniq(t), "")
	if err := s.Create(context.Background(), id, "again", ""); err == nil {
		t.Fatal("inserting the same id twice should fail")
	}
}

func TestGetNotFound(t *testing.T) {
	s, _ := setup(t)
	id, _ := ids.NewV7()
	_, err := s.Get(context.Background(), id)
	if !errors.Is(err, note.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdate(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()

	id := create(t, s, "Before "+uniq(t), "old body")
	before, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(20 * time.Millisecond) // make the timestamp comparison meaningful

	newTitle := "After " + uniq(t)
	if err := s.Update(ctx, id, newTitle, "new body"); err != nil {
		t.Fatalf("Update: %v", err)
	}

	after, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.Title != newTitle || after.Body != "new body" {
		t.Errorf("not updated: %+v", after)
	}
	if !after.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("updatedAt not bumped: before=%v after=%v", before.UpdatedAt, after.UpdatedAt)
	}
	if !after.CreatedAt.Equal(before.CreatedAt) {
		t.Errorf("createdAt changed: before=%v after=%v", before.CreatedAt, after.CreatedAt)
	}
}

func TestUpdateIsIdempotent(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	id := create(t, s, "Idem "+uniq(t), "x")
	for i := 0; i < 3; i++ {
		if err := s.Update(ctx, id, "Same title "+id[24:], "same body"); err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
}

func TestUpdateNotFound(t *testing.T) {
	s, _ := setup(t)
	id, _ := ids.NewV7()
	err := s.Update(context.Background(), id, "t", "b")
	if !errors.Is(err, note.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestLargeBodyRoundTrip(t *testing.T) {
	s, _ := setup(t)
	body := strings.Repeat("a", note.BodyMaxLen) // exactly the maximum allowed
	id := create(t, s, "Large "+uniq(t), body)
	got, err := s.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Body) != len(body) {
		t.Errorf("body length = %d, want %d", len(got.Body), len(body))
	}
}

func TestDatabaseRejectsOversizedValues(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()

	id, _ := ids.NewV7()
	if err := s.Create(ctx, id, strings.Repeat("a", note.TitleMaxLen+1), ""); err == nil {
		t.Error("title longer than 255 characters should be rejected by the database")
	}
	id, _ = ids.NewV7()
	if err := s.Create(ctx, id, "", ""); err == nil {
		t.Error("empty title should be rejected by the database")
	}
	id, _ = ids.NewV7()
	if err := s.Create(ctx, id, "ok "+uniq(t), strings.Repeat("a", note.BodyMaxLen+1)); err == nil {
		t.Error("body longer than 1048576 characters should be rejected by the database")
	}
}

func TestListSearch(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	m := uniq(t)

	create(t, s, "Weekly Meeting "+m, "")
	create(t, s, "meeting notes "+m, "")
	create(t, s, "Groceries "+m, "the word meeting appears only in the body")
	create(t, s, "Unrelated "+m, "")

	t.Run("case insensitive substring in title only", func(t *testing.T) {
		// Upper-case query must match the lower-case and mixed-case titles.
		res, err := s.List(ctx, note.ListParams{Query: "MEETING", Page: 1, Limit: 100,
			Sort: []note.SortField{{Field: note.SortTitle}}})
		if err != nil {
			t.Fatal(err)
		}
		var mine []string
		for _, it := range res.Items {
			if strings.HasSuffix(it.Title, m) {
				mine = append(mine, it.Title)
			}
		}
		want := []string{"meeting notes " + m, "Weekly Meeting " + m}
		if fmt.Sprint(mine) != fmt.Sprint(want) {
			t.Errorf("matches = %v, want %v (body-only match must not be returned)", mine, want)
		}
	})

	t.Run("matches inside a word", func(t *testing.T) {
		res, err := s.List(ctx, note.ListParams{Query: "eetin", Page: 1, Limit: 100,
			Sort: []note.SortField{{Field: note.SortTitle}}})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total < 2 {
			t.Errorf("total = %d, want at least 2", res.Total)
		}
	})

	t.Run("no match returns empty page", func(t *testing.T) {
		res, err := s.List(ctx, note.ListParams{Query: "zzz-" + m + "-zzz", Page: 1, Limit: 20,
			Sort: []note.SortField{{Field: note.SortUpdatedAt, Desc: true}}})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != 0 || len(res.Items) != 0 || res.Items == nil {
			t.Errorf("want empty non-nil items and total 0, got %+v", res)
		}
	})
}

func TestListSearchEscapesWildcards(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	m := uniq(t)

	create(t, s, "100% done "+m, "")
	create(t, s, "1000 done "+m, "")
	create(t, s, "snake_case "+m, "")
	create(t, s, "snakeXcase "+m, "")
	create(t, s, `back\slash `+m, "")

	search := func(q string) []string {
		t.Helper()
		res, err := s.List(ctx, note.ListParams{Query: q, Page: 1, Limit: 100,
			Sort: []note.SortField{{Field: note.SortTitle}}})
		if err != nil {
			t.Fatalf("List(%q): %v", q, err)
		}
		var mine []string
		for _, it := range res.Items {
			if strings.HasSuffix(it.Title, m) {
				mine = append(mine, it.Title)
			}
		}
		return mine
	}

	if got := search("100% done"); len(got) != 1 || got[0] != "100% done "+m {
		t.Errorf("%% must match literally, got %v", got)
	}
	if got := search("snake_case"); len(got) != 1 || got[0] != "snake_case "+m {
		t.Errorf("_ must match literally, got %v", got)
	}
	if got := search(`back\slash`); len(got) != 1 {
		t.Errorf(`\ must match literally, got %v`, got)
	}
	if got := search("%"); len(got) != 1 {
		t.Errorf("a lone %% should only match titles containing a percent sign, got %v", got)
	}
}

func TestListPaginationAndSort(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	m := uniq(t)

	// Titles chosen so alphabetical order differs from creation order.
	for _, name := range []string{"delta", "alpha", "echo", "bravo", "charlie"} {
		create(t, s, name+" "+m, "")
		time.Sleep(5 * time.Millisecond)
	}

	list := func(page, limit int, sort ...note.SortField) note.ListResult {
		t.Helper()
		res, err := s.List(ctx, note.ListParams{Query: m, Page: page, Limit: limit, Sort: sort})
		if err != nil {
			t.Fatalf("List page=%d: %v", page, err)
		}
		return res
	}
	short := func(items []note.Summary) string {
		out := make([]string, len(items))
		for i, it := range items {
			out[i] = strings.Fields(it.Title)[0]
		}
		return strings.Join(out, ",")
	}

	asc := note.SortField{Field: note.SortTitle}

	p1 := list(1, 2, asc)
	p2 := list(2, 2, asc)
	p3 := list(3, 2, asc)
	if short(p1.Items) != "alpha,bravo" || short(p2.Items) != "charlie,delta" || short(p3.Items) != "echo" {
		t.Errorf("title asc pages = [%s] [%s] [%s]", short(p1.Items), short(p2.Items), short(p3.Items))
	}
	if p1.Total != 5 || p3.Total != 5 {
		t.Errorf("totals = %d / %d, want 5", p1.Total, p3.Total)
	}

	if beyond := list(4, 2, asc); len(beyond.Items) != 0 || beyond.Items == nil || beyond.Total != 5 {
		t.Errorf("page beyond the end: %+v", beyond)
	}
	if huge := list(1<<40, 100, asc); len(huge.Items) != 0 || huge.Total != 5 {
		t.Errorf("huge page number should be an empty page, got %+v", huge)
	}

	desc := list(1, 10, note.SortField{Field: note.SortTitle, Desc: true})
	if short(desc.Items) != "echo,delta,charlie,bravo,alpha" {
		t.Errorf("title desc = %s", short(desc.Items))
	}

	newest := list(1, 10, note.SortField{Field: note.SortUpdatedAt, Desc: true})
	if short(newest.Items) != "charlie,bravo,echo,alpha,delta" {
		t.Errorf("updatedAt desc = %s (creation order was delta,alpha,echo,bravo,charlie)", short(newest.Items))
	}
	oldest := list(1, 10, note.SortField{Field: note.SortUpdatedAt})
	if short(oldest.Items) != "delta,alpha,echo,bravo,charlie" {
		t.Errorf("updatedAt asc = %s", short(oldest.Items))
	}

	// Editing a note moves it to the top of "newest first".
	var deltaID string
	for _, it := range oldest.Items {
		if strings.HasPrefix(it.Title, "delta") {
			deltaID = it.ID
		}
	}
	if err := s.Update(ctx, deltaID, "delta "+m, "edited"); err != nil {
		t.Fatal(err)
	}
	newest = list(1, 10, note.SortField{Field: note.SortUpdatedAt, Desc: true})
	if got := short(newest.Items); !strings.HasPrefix(got, "delta,") {
		t.Errorf("edited note should be first by updatedAt desc, got %s", got)
	}

	multi := list(1, 10, asc, note.SortField{Field: note.SortUpdatedAt, Desc: true})
	if short(multi.Items) != "alpha,bravo,charlie,delta,echo" {
		t.Errorf("multi-field sort = %s", short(multi.Items))
	}
}

func TestListPaginationNeverRepeatsOrSkips(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	m := uniq(t)

	// Identical titles force the id tiebreaker to decide the order.
	for i := 0; i < 7; i++ {
		create(t, s, "same "+m, "")
	}

	seen := map[string]bool{}
	for page := 1; page <= 4; page++ {
		res, err := s.List(ctx, note.ListParams{Query: m, Page: page, Limit: 2,
			Sort: []note.SortField{{Field: note.SortTitle}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range res.Items {
			if seen[it.ID] {
				t.Fatalf("note %s appeared on more than one page", it.ID)
			}
			seen[it.ID] = true
		}
	}
	if len(seen) != 7 {
		t.Errorf("saw %d distinct notes across pages, want 7", len(seen))
	}
}

func TestListExcerpt(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	m := uniq(t)

	create(t, s, "Excerpt "+m, "# Big heading\n\nSome **bold** text and a [link](https://example.com).\n"+strings.Repeat("filler ", 5000))

	res, err := s.List(ctx, note.ListParams{Query: m, Page: 1, Limit: 5,
		Sort: []note.SortField{{Field: note.SortUpdatedAt, Desc: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(res.Items))
	}
	ex := res.Items[0].Excerpt
	if !strings.HasPrefix(ex, "Big heading Some bold text and a link.") {
		t.Errorf("excerpt not derived from markdown: %q", ex)
	}
	if n := len([]rune(ex)); n > note.ExcerptMaxLen {
		t.Errorf("excerpt has %d characters, max %d", n, note.ExcerptMaxLen)
	}
}

func TestListSortIsRejectedForUnknownField(t *testing.T) {
	s, _ := setup(t)
	_, err := s.List(context.Background(), note.ListParams{Page: 1, Limit: 5,
		Sort: []note.SortField{{Field: "title; DROP TABLE notes"}}})
	if err == nil {
		t.Fatal("expected an error for an unsupported sort field")
	}
}

func TestSearchUsesTrigramIndex(t *testing.T) {
	_, pool := setup(t)
	ctx := context.Background()

	// Force the planner away from a sequential scan so we can prove the index
	// is *usable* for ILIKE '%term%' (tiny tables otherwise always seq-scan).
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SET enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.Exec(ctx, `RESET enable_seqscan`) }()

	rows, err := conn.Query(ctx, `EXPLAIN SELECT id FROM notes WHERE title ILIKE '%' || 'abc' || '%' ESCAPE '\'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.String(), "notes_title_trgm_idx") {
		t.Errorf("ILIKE search does not use the trigram index:\n%s", plan.String())
	}
}

// ---- case-insensitive search and ordering -----------------------------------

// searchTitles returns the titles (without the run marker) of the matches for q,
// in the order the store returned them.
func searchTitles(t *testing.T, s *store.Store, q, marker string, sort ...note.SortField) []string {
	t.Helper()
	res, err := s.List(context.Background(), note.ListParams{Query: q, Page: 1, Limit: 100, Sort: sort})
	if err != nil {
		t.Fatalf("List(%q): %v", q, err)
	}
	var out []string
	for _, it := range res.Items {
		if strings.HasSuffix(it.Title, " "+marker) {
			out = append(out, strings.TrimSuffix(it.Title, " "+marker))
		}
	}
	return out
}

func TestSearchIsCaseInsensitive(t *testing.T) {
	s, _ := setup(t)
	m := uniq(t)

	for _, title := range []string{"Weekly Meeting", "meeting notes", "MEETING AGENDA", "MeEtInG minutes", "Groceries"} {
		create(t, s, title+" "+m, "")
	}
	want := []string{"MEETING AGENDA", "MeEtInG minutes", "Weekly Meeting", "meeting notes"}

	// Every casing of the query finds every casing of the title, on both the
	// default-sort query and the generic sorted query.
	for _, q := range []string{"meeting", "MEETING", "Meeting", "mEeTiNg", "eEtI", "EETI"} {
		for name, sort := range map[string][]note.SortField{
			"default sort":   nil,
			"title sort":     {{Field: note.SortTitle}},
			"updatedAt asc":  {{Field: note.SortUpdatedAt}},
			"title,-updated": {{Field: note.SortTitle}, {Field: note.SortUpdatedAt, Desc: true}},
		} {
			var got []string
			res, err := s.List(context.Background(), note.ListParams{Query: q, Page: 1, Limit: 100, Sort: sort})
			if err != nil {
				t.Fatalf("%s %q: %v", name, q, err)
			}
			for _, it := range res.Items {
				if strings.HasSuffix(it.Title, " "+m) {
					got = append(got, strings.TrimSuffix(it.Title, " "+m))
				}
			}
			if len(got) != len(want) {
				t.Errorf("%s, q=%q: found %v, want all of %v", name, q, got, want)
			}
		}
	}

	// Casing of the *marker* must not matter either.
	if got := searchTitles(t, s, strings.ToUpper(m), m); len(got) != 5 {
		t.Errorf("upper-cased marker found %d of 5 notes", len(got))
	}
}

func TestSearchIsCaseInsensitiveForNonASCII(t *testing.T) {
	s, pool := setup(t)
	m := uniq(t)

	cases := []struct{ title, query string }{
		{"Café Münster", "CAFÉ"},
		{"ÉCOLE normale", "école"},
		{"Привет мир", "ПРИВЕТ"},
		{"straße", "STRASSE"}, // not a case fold in ILIKE: must NOT match (documents the limit)
	}
	for _, c := range cases {
		create(t, s, c.title+" "+m, "")
	}

	for _, c := range cases[:3] {
		got := searchItemsAll(t, s, c.query, m)
		if len(got) != 1 {
			var ctype string
			_ = pool.QueryRow(context.Background(),
				`SELECT datctype FROM pg_database WHERE datname = current_database()`).Scan(&ctype)
			t.Errorf("search %q should find %q (found %d). Non-ASCII case folding depends on the "+
				"database's LC_CTYPE, which is %q here; it must be a UTF-8 locale, not C/POSIX",
				c.query, c.title, len(got), ctype)
		}
	}
	if got := searchItemsAll(t, s, "STRASSE", m); len(got) != 0 {
		t.Errorf("ß is not case-folded to SS by ILIKE; got %d matches", len(got))
	}
}

func TestSortByTitleIsCaseInsensitive(t *testing.T) {
	s, _ := setup(t)
	m := uniq(t)

	// With a case-sensitive (byte order) collation the capitalised titles would
	// all sort before the lower-case ones: Apple, Dates, banana, cherry.
	for _, title := range []string{"banana", "Apple", "cherry", "Dates", "apple pie", "Banana split"} {
		create(t, s, title+" "+m, "")
	}

	asc := []string{"Apple", "apple pie", "banana", "Banana split", "cherry", "Dates"}
	for name, q := range map[string]string{"with search": m, "without search": ""} {
		t.Run(name, func(t *testing.T) {
			got := searchTitlesAll(t, s, q, m, note.SortField{Field: note.SortTitle})
			if fmt.Sprint(got) != fmt.Sprint(asc) {
				t.Errorf("title asc = %v\nwant       %v", got, asc)
			}

			got = searchTitlesAll(t, s, q, m, note.SortField{Field: note.SortTitle, Desc: true})
			rev := make([]string, len(asc))
			for i, v := range asc {
				rev[len(asc)-1-i] = v
			}
			if fmt.Sprint(got) != fmt.Sprint(rev) {
				t.Errorf("title desc = %v\nwant        %v", got, rev)
			}
		})
	}
}

// searchTitlesAll pages through every result so the check also works for the
// unfiltered list on a database that already holds many notes.
func searchTitlesAll(t *testing.T, s *store.Store, q, marker string, sort ...note.SortField) []string {
	t.Helper()
	var out []string
	for page := 1; ; page++ {
		res, err := s.List(context.Background(), note.ListParams{Query: q, Page: page, Limit: 100, Sort: sort})
		if err != nil {
			t.Fatalf("List page %d: %v", page, err)
		}
		for _, it := range res.Items {
			if strings.HasSuffix(it.Title, " "+marker) {
				out = append(out, strings.TrimSuffix(it.Title, " "+marker))
			}
		}
		if page >= note.TotalPages(res.Total, 100) {
			return out
		}
	}
}

// TestEverySortCombination checks all 12 valid sort expressions, with and
// without a search filter (so all four SQL queries), against an ordering
// computed independently in Go.
func TestEverySortCombination(t *testing.T) {
	s, _ := setup(t)
	m := uniq(t)

	// Equal titles when lower-cased force the second key and the id tiebreak.
	for _, title := range []string{"Bravo", "alpha", "Charlie", "bravo", "Alpha", "delta", "ALPHA"} {
		create(t, s, title+" "+m, "")
		time.Sleep(3 * time.Millisecond)
	}
	// Reshuffle updated_at so it differs from creation order.
	all := searchItemsAll(t, s, m, m)
	for _, i := range []int{2, 5, 0} {
		if err := s.Update(context.Background(), all[i].ID, all[i].Title, "edited"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Millisecond)
	}
	items := searchItemsAll(t, s, m, m) // current state, including new updated_at values

	fields := []string{note.SortTitle, note.SortUpdatedAt}
	var combos [][]note.SortField
	for _, f := range fields {
		for _, d := range []bool{false, true} {
			combos = append(combos, []note.SortField{{Field: f, Desc: d}})
		}
	}
	for _, d1 := range []bool{false, true} {
		for _, d2 := range []bool{false, true} {
			combos = append(combos,
				[]note.SortField{{Field: note.SortTitle, Desc: d1}, {Field: note.SortUpdatedAt, Desc: d2}},
				[]note.SortField{{Field: note.SortUpdatedAt, Desc: d1}, {Field: note.SortTitle, Desc: d2}},
			)
		}
	}
	if len(combos) != 12 {
		t.Fatalf("expected 12 combinations, built %d", len(combos))
	}

	for _, sortBy := range combos {
		want := expectedOrder(items, sortBy)
		for name, q := range map[string]string{"search": m, "list": ""} {
			got := idsOf(searchItemsAll(t, s, q, m, sortBy...))
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s sort %+v:\n got %v\nwant %v", name, sortBy, got, want)
			}
		}
	}
}

// searchItemsAll returns this run's notes (title ends with the marker), in
// store order, paging through everything.
func searchItemsAll(t *testing.T, s *store.Store, q, marker string, sort ...note.SortField) []note.Summary {
	t.Helper()
	var out []note.Summary
	for page := 1; ; page++ {
		res, err := s.List(context.Background(), note.ListParams{Query: q, Page: page, Limit: 100, Sort: sort})
		if err != nil {
			t.Fatalf("List page %d: %v", page, err)
		}
		for _, it := range res.Items {
			if strings.HasSuffix(it.Title, " "+marker) {
				out = append(out, it)
			}
		}
		if page >= note.TotalPages(res.Total, 100) {
			return out
		}
	}
}

func idsOf(items []note.Summary) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

// expectedOrder sorts items the way the API contract describes: by each key in
// turn (title case-insensitively), then by id descending.
func expectedOrder(items []note.Summary, sortBy []note.SortField) []string {
	cp := append([]note.Summary(nil), items...)
	sort.SliceStable(cp, func(i, j int) bool {
		for _, k := range sortBy {
			var c int
			switch k.Field {
			case note.SortTitle:
				c = strings.Compare(strings.ToLower(cp[i].Title), strings.ToLower(cp[j].Title))
			case note.SortUpdatedAt:
				c = cp[i].UpdatedAt.Compare(cp[j].UpdatedAt)
			}
			if c != 0 {
				if k.Desc {
					return c > 0
				}
				return c < 0
			}
		}
		return cp[i].ID > cp[j].ID
	})
	return idsOf(cp)
}

// TestListSearchSubstringPositions makes sure the match can be anywhere in the
// title (start, middle, end), in any casing.
func TestListSearchSubstringPositions(t *testing.T) {
	s, _ := setup(t)
	m := uniq(t)
	id := create(t, s, "Project Alpha "+m, "")

	for _, q := range []string{
		"PROJECT ALPHA " + m, // whole title
		"project",            // prefix (other runs' notes may match too; checked below)
		"ct alpha " + m,      // middle to end
		"oject al",           // middle
		strings.ToUpper(m),   // suffix only
	} {
		var found bool
		for page := 1; ; page++ {
			res, err := s.List(context.Background(), note.ListParams{Query: q, Page: page, Limit: 100,
				Sort: []note.SortField{{Field: note.SortUpdatedAt, Desc: true}}})
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range res.Items {
				found = found || it.ID == id
			}
			if found || page >= note.TotalPages(res.Total, 100) {
				break
			}
		}
		if !found {
			t.Errorf("query %q did not find the note", q)
		}
	}
}
