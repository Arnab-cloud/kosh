// Command migrate runs database migrations by hand.
//
//	migrate up        apply all pending migrations
//	migrate down      roll back the most recent migration
//	migrate status    show which migrations are applied
//	migrate reset --yes   roll back EVERYTHING (drops the notes table and its data)
//
// It reads DATABASE_URL from the environment (task backend:migrate:* loads
// backend/.env first). The server applies pending migrations by itself on
// startup unless AUTO_MIGRATE=false; this tool is for rolling back and for
// inspecting state.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Arnab-cloud/kosh/backend/internal/migrate"
)

const usage = "usage: migrate up | down | status | reset --yes"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", usage)
	}

	url := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if url == "" {
		return fmt.Errorf("DATABASE_URL is not set (copy .env.example to .env)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	switch args[0] {
	case "up":
		return migrate.Up(ctx, url, logger)
	case "down":
		return migrate.Down(ctx, url, logger)
	case "status":
		return migrate.Status(ctx, url, os.Stdout)
	case "reset":
		if len(args) < 2 || args[1] != "--yes" {
			return fmt.Errorf("reset deletes all notes; re-run with --yes to confirm\n%s", usage)
		}
		return migrate.Reset(ctx, url, logger)
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}
