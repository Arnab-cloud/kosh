// Package store implements note.Store on top of Postgres.
//
// It contains no SQL. Every statement lives in queries/notes.sql and is turned
// into type-safe Go by sqlc (package dbgen). Edit the SQL, then run
// `task backend:gen`.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Arnab-cloud/kosh/backend/internal/note"
	"github.com/Arnab-cloud/kosh/backend/internal/store/dbgen"
)

// excerptSourceChars is how much of each body the list queries fetch. The
// excerpt is at most 160 characters, so there is no need to read whole bodies
// (up to 1 MiB) for every row of a list.
const excerptSourceChars = 1000

// Store is a Postgres-backed note.Store.
type Store struct {
	q *dbgen.Queries
}

var _ note.Store = (*Store)(nil)

// New wraps an existing connection pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{q: dbgen.New(pool)}
}

// Ping runs a trivial query so /healthz proves the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	if _, err := s.q.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

// Create inserts a note with a caller-generated id. created_at and updated_at
// default to now() in the database.
func (s *Store) Create(ctx context.Context, id, title, body string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}
	if err := s.q.CreateNote(ctx, dbgen.CreateNoteParams{ID: uid, Title: title, Body: body}); err != nil {
		return fmt.Errorf("insert note: %w", err)
	}
	return nil
}

// Get returns one note or note.ErrNotFound.
func (s *Store) Get(ctx context.Context, id string) (note.Note, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return note.Note{}, err
	}
	row, err := s.q.GetNote(ctx, uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return note.Note{}, note.ErrNotFound
	}
	if err != nil {
		return note.Note{}, fmt.Errorf("select note: %w", err)
	}
	return note.Note{
		ID:        row.ID,
		Title:     row.Title,
		Body:      row.Body,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

// Update replaces title and body and sets updated_at. It returns
// note.ErrNotFound when no row matched.
func (s *Store) Update(ctx context.Context, id, title, body string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}
	n, err := s.q.UpdateNote(ctx, dbgen.UpdateNoteParams{ID: uid, Title: title, Body: body})
	if err != nil {
		return fmt.Errorf("update note: %w", err)
	}
	if n == 0 {
		return note.ErrNotFound
	}
	return nil
}

// List returns one page of summaries plus the total number of matches.
//
// Search is a case-insensitive substring match on the title (ILIKE), served by
// the GIN trigram index. The user's text is escaped so %, _ and \ match
// literally. Title ordering is case-insensitive too (see queries/notes.sql).
func (s *Store) List(ctx context.Context, p note.ListParams) (note.ListResult, error) {
	sort, err := newSortArgs(p.Sort)
	if err != nil {
		return note.ListResult{}, err
	}

	search := p.Query != ""
	pattern := likePattern(p.Query)

	var total int64
	if search {
		total, err = s.q.CountSearchNotes(ctx, pattern)
	} else {
		total, err = s.q.CountNotes(ctx)
	}
	if err != nil {
		return note.ListResult{}, fmt.Errorf("count notes: %w", err)
	}

	// A page past the end is simply empty. Returning here also guarantees the
	// OFFSET below cannot overflow, however large the requested page is.
	if p.Page > note.TotalPages(int(total), p.Limit) {
		return note.ListResult{Items: []note.Summary{}, Total: int(total)}, nil
	}

	limit := int64(p.Limit)
	offset := int64(p.Page-1) * limit

	var items []note.Summary
	switch {
	case !search && sort.newestFirst:
		var rows []dbgen.ListNotesByUpdatedAtDescRow
		rows, err = s.q.ListNotesByUpdatedAtDesc(ctx, dbgen.ListNotesByUpdatedAtDescParams{
			ExcerptChars: excerptSourceChars,
			PageLimit:    limit,
			PageOffset:   offset,
		})
		items = summaries(rows, func(r dbgen.ListNotesByUpdatedAtDescRow) note.Summary {
			return summary(r.ID, r.Title, r.BodyHead, r.UpdatedAt)
		})

	case !search:
		var rows []dbgen.ListNotesSortedRow
		rows, err = s.q.ListNotesSorted(ctx, dbgen.ListNotesSortedParams{
			ExcerptChars: excerptSourceChars,
			Sort1Field:   sort.field1,
			Sort1Desc:    sort.desc1,
			Sort2Field:   sort.field2,
			Sort2Desc:    sort.desc2,
			PageLimit:    limit,
			PageOffset:   offset,
		})
		items = summaries(rows, func(r dbgen.ListNotesSortedRow) note.Summary {
			return summary(r.ID, r.Title, r.BodyHead, r.UpdatedAt)
		})

	case sort.newestFirst:
		var rows []dbgen.SearchNotesByUpdatedAtDescRow
		rows, err = s.q.SearchNotesByUpdatedAtDesc(ctx, dbgen.SearchNotesByUpdatedAtDescParams{
			ExcerptChars: excerptSourceChars,
			Pattern:      pattern,
			PageLimit:    limit,
			PageOffset:   offset,
		})
		items = summaries(rows, func(r dbgen.SearchNotesByUpdatedAtDescRow) note.Summary {
			return summary(r.ID, r.Title, r.BodyHead, r.UpdatedAt)
		})

	default:
		var rows []dbgen.SearchNotesSortedRow
		rows, err = s.q.SearchNotesSorted(ctx, dbgen.SearchNotesSortedParams{
			ExcerptChars: excerptSourceChars,
			Pattern:      pattern,
			Sort1Field:   sort.field1,
			Sort1Desc:    sort.desc1,
			Sort2Field:   sort.field2,
			Sort2Desc:    sort.desc2,
			PageLimit:    limit,
			PageOffset:   offset,
		})
		items = summaries(rows, func(r dbgen.SearchNotesSortedRow) note.Summary {
			return summary(r.ID, r.Title, r.BodyHead, r.UpdatedAt)
		})
	}
	if err != nil {
		return note.ListResult{}, fmt.Errorf("list notes: %w", err)
	}

	return note.ListResult{Items: items, Total: int(total)}, nil
}

// ---- helpers ----------------------------------------------------------------

// sortArgs is the validated sort order in the shape the SQL expects: up to two
// keys, each a field name ("title" or "updatedAt", "" when unused) plus a
// direction. newestFirst marks the default order (-updatedAt), which has its own
// index-friendly query.
type sortArgs struct {
	field1, field2 string
	desc1, desc2   bool
	newestFirst    bool
}

// newSortArgs validates sort and converts it. An empty sort means newest first.
// Only the two whitelisted fields are accepted and each may appear once.
func newSortArgs(sort []note.SortField) (sortArgs, error) {
	if len(sort) == 0 {
		return sortArgs{field1: note.SortUpdatedAt, desc1: true, newestFirst: true}, nil
	}
	if len(sort) > 2 {
		return sortArgs{}, fmt.Errorf("at most 2 sort fields are supported, got %d", len(sort))
	}

	var a sortArgs
	seen := map[string]bool{}
	for i, f := range sort {
		if f.Field != note.SortUpdatedAt && f.Field != note.SortTitle {
			return sortArgs{}, fmt.Errorf("unsupported sort field %q", f.Field)
		}
		if seen[f.Field] {
			return sortArgs{}, fmt.Errorf("duplicate sort field %q", f.Field)
		}
		seen[f.Field] = true

		if i == 0 {
			a.field1, a.desc1 = f.Field, f.Desc
		} else {
			a.field2, a.desc2 = f.Field, f.Desc
		}
	}
	a.newestFirst = len(sort) == 1 && a.field1 == note.SortUpdatedAt && a.desc1
	return a, nil
}

// likePattern turns the user's search text into an ILIKE substring pattern with
// %, _ and \ escaped so they match literally.
func likePattern(q string) string {
	return "%" + note.EscapeLike(q) + "%"
}

// parseUUID converts the API's string id into the driver type.
func parseUUID(id string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(id); err != nil {
		return pgtype.UUID{}, fmt.Errorf("invalid note id %q: %w", id, err)
	}
	return u, nil
}

func summary(id, title, bodyHead string, updatedAt pgtype.Timestamptz) note.Summary {
	return note.Summary{
		ID:        id,
		Title:     title,
		Excerpt:   note.Excerpt(bodyHead),
		UpdatedAt: updatedAt.Time,
	}
}

// summaries maps generated row structs (one distinct type per query) to
// note.Summary, always returning a non-nil slice.
func summaries[R any](rows []R, conv func(R) note.Summary) []note.Summary {
	out := make([]note.Summary, 0, len(rows))
	for _, r := range rows {
		out = append(out, conv(r))
	}
	return out
}
