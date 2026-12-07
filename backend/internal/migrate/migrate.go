// Package migrate applies and rolls back the embedded SQL migrations using
// goose. Each file in migrations/ has a "-- +goose Up" and a "-- +goose Down"
// section.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/pressly/goose/v3"

	"github.com/Arnab-cloud/kosh/backend/migrations"
)

// provider opens the database and builds a goose provider over the embedded
// migrations. The returned func closes the connection.
func provider(databaseURL string) (*goose.Provider, func(), error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("open database for migrations: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("create migration provider: %w", err)
	}
	return p, func() { _ = db.Close() }, nil
}

// Up applies every pending migration. It is safe to call on every startup:
// already-applied migrations are skipped.
func Up(ctx context.Context, databaseURL string, logger *slog.Logger) error {
	p, closeDB, err := provider(databaseURL)
	if err != nil {
		return err
	}
	defer closeDB()

	results, err := p.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	for _, r := range results {
		logger.Info("migration applied",
			"version", r.Source.Version,
			"file", r.Source.Path,
			"duration", r.Duration.String(),
		)
	}
	if len(results) == 0 {
		logger.Info("database schema is up to date")
	}
	return nil
}

// Down rolls back the most recently applied migration by running its
// "-- +goose Down" section. With nothing applied it does nothing.
func Down(ctx context.Context, databaseURL string, logger *slog.Logger) error {
	p, closeDB, err := provider(databaseURL)
	if err != nil {
		return err
	}
	defer closeDB()

	r, err := p.Down(ctx)
	if errors.Is(err, goose.ErrNoNextVersion) {
		logger.Info("nothing to roll back")
		return nil
	}
	if err != nil {
		return fmt.Errorf("roll back migration: %w", err)
	}
	logger.Info("migration rolled back",
		"version", r.Source.Version,
		"file", r.Source.Path,
		"duration", r.Duration.String(),
	)
	return nil
}

// Reset rolls back every applied migration, newest first. It destroys all data
// in the tables the migrations created.
func Reset(ctx context.Context, databaseURL string, logger *slog.Logger) error {
	p, closeDB, err := provider(databaseURL)
	if err != nil {
		return err
	}
	defer closeDB()

	results, err := p.DownTo(ctx, 0)
	if err != nil && !errors.Is(err, goose.ErrNoNextVersion) {
		return fmt.Errorf("roll back migrations: %w", err)
	}
	for _, r := range results {
		logger.Info("migration rolled back",
			"version", r.Source.Version,
			"file", r.Source.Path,
			"duration", r.Duration.String(),
		)
	}
	if len(results) == 0 {
		logger.Info("nothing to roll back")
	}
	return nil
}

// Status writes one line per known migration: version, file, state and, for
// applied ones, when they were applied.
func Status(ctx context.Context, databaseURL string, w io.Writer) error {
	p, closeDB, err := provider(databaseURL)
	if err != nil {
		return err
	}
	defer closeDB()

	statuses, err := p.Status(ctx)
	if err != nil {
		return fmt.Errorf("read migration status: %w", err)
	}
	for _, s := range statuses {
		applied := "-"
		if !s.AppliedAt.IsZero() {
			applied = s.AppliedAt.UTC().Format("2006-01-02 15:04:05Z")
		}
		if _, err := fmt.Fprintf(w, "%05d  %-28s %-8s %s\n", s.Source.Version, s.Source.Path, s.State, applied); err != nil {
			return err
		}
	}
	return nil
}
