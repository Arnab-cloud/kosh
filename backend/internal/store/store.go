// Package store implements note.Store on top of Postgres using pgx.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Arnab-cloud/kosh/backend/internal/note"
)

// excerptSourceChars is how much of each body the list query fetches. The
// excerpt is at most 160 characters, so there is no need to read whole bodies
// (up to 1 MiB) for every row of a list.
const excerptSourceChars = 1000

// Store is a Postgres-backed note.Store.
type Store struct {
	pool *pgxpool.Pool
}

var _ note.Store = (*Store)(nil)

// New wraps an existing connection pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping runs a trivial query so /healthz proves the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	if err := s.pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

// Create inserts a note with a caller-generated id. created_at and updated_at
// default to now() in the database.
func (s *Store) Create(ctx context.Context, id, title, body string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO notes (id, title, body) VALUES ($1::uuid, $2, $3)`,
		id, title, body,
	)
	if err != nil {
		return fmt.Errorf("insert note: %w", err)
	}
	return nil
}

// Get returns one note or note.ErrNotFound.
func (s *Store) Get(ctx context.Context, id string) (note.Note, error) {
	var n note.Note
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, title, body, created_at, updated_at
		   FROM notes
		  WHERE id = $1::uuid`,
		id,
	).Scan(&n.ID, &n.Title, &n.Body, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return note.Note{}, note.ErrNotFound
	}
	if err != nil {
		return note.Note{}, fmt.Errorf("select note: %w", err)
	}
	return n, nil
}

// Update replaces title and body and sets updated_at. It returns
// note.ErrNotFound when no row matched.
func (s *Store) Update(ctx context.Context, id, title, body string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE notes
		    SET title = $2, body = $3, updated_at = now()
		  WHERE id = $1::uuid`,
		id, title, body,
	)
	if err != nil {
		return fmt.Errorf("update note: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return note.ErrNotFound
	}
	return nil
}

// List returns one page of summaries plus the total number of matches.
//
// Search is a case-insensitive substring match on the title (ILIKE), served by
// the GIN trigram index. The user's text is escaped so % and _ match literally.
func (s *Store) List(ctx context.Context, p note.ListParams) (note.ListResult, error) {
	var (
		where string
		args  []any
	)
	if p.Query != "" {
		where = ` WHERE title ILIKE '%' || $1 || '%' ESCAPE '\'`
		args = append(args, note.EscapeLike(p.Query))
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM notes`+where, args...).Scan(&total); err != nil {
		return note.ListResult{}, fmt.Errorf("count notes: %w", err)
	}

	// A page past the end is simply empty. Returning here also guarantees the
	// OFFSET below cannot overflow, however large the requested page is.
	if p.Page > note.TotalPages(total, p.Limit) {
		return note.ListResult{Items: []note.Summary{}, Total: total}, nil
	}

	order, err := orderBy(p.Sort)
	if err != nil {
		return note.ListResult{}, err
	}

	query := fmt.Sprintf(
		`SELECT id::text, title, left(body, %d), updated_at FROM notes%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		excerptSourceChars, where, order, len(args)+1, len(args)+2,
	)
	args = append(args, p.Limit, (p.Page-1)*p.Limit)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return note.ListResult{}, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()

	items := make([]note.Summary, 0, p.Limit)
	for rows.Next() {
		var (
			sm     note.Summary
			prefix string
		)
		if err := rows.Scan(&sm.ID, &sm.Title, &prefix, &sm.UpdatedAt); err != nil {
			return note.ListResult{}, fmt.Errorf("scan note summary: %w", err)
		}
		sm.Excerpt = note.Excerpt(prefix)
		items = append(items, sm)
	}
	if err := rows.Err(); err != nil {
		return note.ListResult{}, fmt.Errorf("iterate notes: %w", err)
	}

	return note.ListResult{Items: items, Total: total}, nil
}

// orderBy builds an ORDER BY clause from validated sort fields. Column names
// come from a fixed whitelist, never from user input. The trailing id makes the
// order total, so pagination never skips or repeats rows. It is written as
// notes.id because the query selects id::text AS id, and a bare "id" in ORDER BY
// would bind to that text output column instead of the uuid column.
func orderBy(sort []note.SortField) (string, error) {
	if len(sort) == 0 {
		sort = []note.SortField{{Field: note.SortUpdatedAt, Desc: true}}
	}

	parts := make([]string, 0, len(sort)+1)
	for _, f := range sort {
		var col string
		switch f.Field {
		case note.SortUpdatedAt:
			col = "updated_at"
		case note.SortTitle:
			col = "title"
		default:
			return "", fmt.Errorf("unsupported sort field %q", f.Field)
		}
		dir := "ASC"
		if f.Desc {
			dir = "DESC"
		}
		parts = append(parts, col+" "+dir)
	}
	parts = append(parts, "notes.id DESC")
	return strings.Join(parts, ", "), nil
}
