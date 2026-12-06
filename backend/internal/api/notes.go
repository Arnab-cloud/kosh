package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Arnab-cloud/kosh/backend/internal/ids"
	"github.com/Arnab-cloud/kosh/backend/internal/note"
)

// noteInputBody is the JSON shape of POST /v1/notes and PUT /v1/notes/{id}.
// Pointers distinguish "missing" from "empty".
type noteInputBody struct {
	Title *string `json:"title"`
	Body  *string `json:"body"`
}

type listResponse struct {
	Data        []note.Summary `json:"data"`
	Limit       int            `json:"limit"`
	CurrentPage int            `json:"currentPage"`
	TotalPages  int            `json:"totalPages"`
	TotalItems  int            `json:"totalItems"`
}

type createdResponse struct {
	ID string `json:"id"`
}

// handleNotes serves /v1/notes (list and create).
func (s *server) handleNotes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listNotes(w, r)
	case http.MethodPost:
		s.createNote(w, r)
	default:
		writeMethodNotAllowed(w, "GET, POST")
	}
}

// handleNote serves /v1/notes/{id} (get and replace).
func (s *server) handleNote(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getNote(w, r)
	case http.MethodPut:
		s.updateNote(w, r)
	default:
		writeMethodNotAllowed(w, "GET, PUT")
	}
}

func (s *server) listNotes(w http.ResponseWriter, r *http.Request) {
	params, errs := note.ParseListQuery(r.URL.Query())
	if len(errs) > 0 {
		writeProblem(w, http.StatusBadRequest, "one or more query parameters are invalid", errs...)
		return
	}

	ctx, cancel := requestContext(r)
	defer cancel()

	res, err := s.store.List(ctx, params)
	if err != nil {
		s.internalError(w, r, err)
		return
	}

	items := res.Items
	if items == nil {
		items = []note.Summary{} // encode as [] rather than null
	}
	writeJSON(w, http.StatusOK, listResponse{
		Data:        items,
		Limit:       params.Limit,
		CurrentPage: params.Page,
		TotalPages:  note.TotalPages(res.Total, params.Limit),
		TotalItems:  res.Total,
	})
}

func (s *server) createNote(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeNoteInput(w, r)
	if !ok {
		return
	}

	id, err := ids.NewV7()
	if err != nil {
		s.internalError(w, r, err)
		return
	}

	ctx, cancel := requestContext(r)
	defer cancel()

	if err := s.store.Create(ctx, id, in.Title, in.Body); err != nil {
		s.internalError(w, r, err)
		return
	}

	w.Header().Set("Location", "/v1/notes/"+id)
	writeJSON(w, http.StatusCreated, createdResponse{ID: id})
}

func (s *server) getNote(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	ctx, cancel := requestContext(r)
	defer cancel()

	n, err := s.store.Get(ctx, id)
	if errors.Is(err, note.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "note not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *server) updateNote(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	in, ok := decodeNoteInput(w, r)
	if !ok {
		return
	}

	ctx, cancel := requestContext(r)
	defer cancel()

	err := s.store.Update(ctx, id, in.Title, in.Body)
	if errors.Is(err, note.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "note not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseID validates the {id} path value. On failure it writes a 400 and
// returns false.
func parseID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := ids.Parse(r.PathValue("id"))
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid note id",
			note.FieldError{Field: "id", Message: "must be a valid UUID"})
		return "", false
	}
	return id, true
}

// decodeNoteInput reads and validates a create/update body. On failure it
// writes the problem response (400 or 413) and returns false.
func decodeNoteInput(w http.ResponseWriter, r *http.Request) (note.Input, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields() // the contract sets additionalProperties: false

	var body noteInputBody
	if err := dec.Decode(&body); err != nil {
		writeDecodeProblem(w, err)
		return note.Input{}, false
	}
	// Reject trailing content such as a second JSON document.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeProblem(w, http.StatusRequestEntityTooLarge, "request body exceeds the size limit")
			return note.Input{}, false
		}
		writeProblem(w, http.StatusBadRequest, "request body must contain a single JSON object")
		return note.Input{}, false
	}

	in, errs := note.ValidateInput(body.Title, body.Body)
	if len(errs) > 0 {
		writeProblem(w, http.StatusBadRequest, "one or more fields are invalid", errs...)
		return note.Input{}, false
	}
	return in, true
}

func writeDecodeProblem(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeProblem(w, http.StatusRequestEntityTooLarge, "request body exceeds the size limit")
	case errors.Is(err, io.EOF):
		writeProblem(w, http.StatusBadRequest, "request body is empty")
	default:
		writeProblem(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
	}
}
