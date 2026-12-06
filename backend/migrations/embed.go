// Package migrations embeds the forward-only SQL migrations so the binary can
// apply them on startup. Never edit a migration that has been merged; add a
// new numbered file instead.
package migrations

import "embed"

// FS holds every *.sql migration at its root.
//
//go:embed *.sql
var FS embed.FS
