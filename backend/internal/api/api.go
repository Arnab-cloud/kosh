// Package api implements the HTTP layer described by api/openapi.yaml.
package api

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"net/http"
	"time"

	"github.com/Arnab-cloud/kosh/backend/internal/note"
)

const (
	// maxBodyBytes caps request bodies. A body of 1,048,576 four-byte
	// characters is 4 MiB, so 5 MiB leaves room for the title and JSON framing.
	maxBodyBytes = 5 << 20

	// requestTimeout bounds how long a handler may spend talking to the store.
	requestTimeout = 15 * time.Second

	// healthTimeout bounds the database check behind /healthz.
	healthTimeout = 5 * time.Second
)

// Options configures the HTTP handler.
type Options struct {
	Store note.Store
	// Token is the static bearer token required on /v1 routes.
	Token string
	// AllowedOrigin is the single origin permitted by CORS. Empty disables CORS.
	AllowedOrigin string
	// Logger defaults to a discarding logger.
	Logger *slog.Logger
}

type server struct {
	store         note.Store
	tokenDigest   [sha256.Size]byte
	allowedOrigin string
	logger        *slog.Logger
}

// New builds the HTTP handler with all routes and middleware.
func New(o Options) http.Handler {
	logger := o.Logger
	if logger == nil {
		logger = discardLogger()
	}

	s := &server{
		store:         o.Store,
		tokenDigest:   sha256.Sum256([]byte(o.Token)),
		allowedOrigin: o.AllowedOrigin,
		logger:        logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.Handle("/v1/notes", s.auth(http.HandlerFunc(s.handleNotes)))
	mux.Handle("/v1/notes/{id}", s.auth(http.HandlerFunc(s.handleNote)))
	mux.HandleFunc("/", s.handleNotFound)

	var h http.Handler = mux
	h = s.cors(h)
	h = s.logRequests(h)
	h = s.recoverPanics(h)
	return h
}

func (s *server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusNotFound, "no such route")
}

// internalError logs err and sends a generic 500 so internals never leak.
func (s *server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Error("request failed",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err,
	)
	writeProblem(w, http.StatusInternalServerError, "internal server error")
}

func requestContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), requestTimeout)
}
