// Package migrations embeds the SQL migrations so the binary can apply (and
// roll back) them. Every file has a "-- +goose Up" and a "-- +goose Down"
// section; Down must undo Up. Never change the Up section of a migration that
// has been merged; add a new numbered file instead.
package migrations

import "embed"

// FS holds every *.sql migration at its root.
//
//go:embed *.sql
var FS embed.FS
