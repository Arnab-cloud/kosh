package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Arnab-cloud/kosh/backend/internal/note"
)

const (
	testToken  = "test-token"
	testOrigin = "https://kosh.example.com"
	validID    = "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60"
)

var uuidV7Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// fakeStore is an in-memory note.Store that records what the handlers pass in.
type fakeStore struct {
	mu    sync.Mutex
	notes map[string]note.Note

	pingErr error
	failAll error // when set, every data call returns it

	listParams note.ListParams
	listResult note.ListResult
}

func newFakeStore() *fakeStore {
	return &fakeStore{notes: map[string]note.Note{}}
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) Create(_ context.Context, id, title, body string) error {
	if f.failAll != nil {
		return f.failAll
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now().UTC()
	f.notes[id] = note.Note{ID: id, Title: title, Body: body, CreatedAt: now, UpdatedAt: now}
	return nil
}

func (f *fakeStore) Get(_ context.Context, id string) (note.Note, error) {
	if f.failAll != nil {
		return note.Note{}, f.failAll
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.notes[id]
	if !ok {
		return note.Note{}, note.ErrNotFound
	}
	return n, nil
}

func (f *fakeStore) Update(_ context.Context, id, title, body string) error {
	if f.failAll != nil {
		return f.failAll
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.notes[id]
	if !ok {
		return note.ErrNotFound
	}
	n.Title, n.Body, n.UpdatedAt = title, body, time.Now().UTC()
	f.notes[id] = n
	return nil
}

func (f *fakeStore) List(_ context.Context, p note.ListParams) (note.ListResult, error) {
	if f.failAll != nil {
		return note.ListResult{}, f.failAll
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listParams = p
	return f.listResult, nil
}

func newTestServer(t *testing.T, store note.Store, origin string) http.Handler {
	t.Helper()
	return New(Options{Store: store, Token: testToken, AllowedOrigin: origin})
}

type req struct {
	method string
	path   string
	body   string
	token  string // empty = no Authorization header
	header map[string]string
}

func do(t *testing.T, h http.Handler, r req) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	} else {
		body = strings.NewReader("")
	}
	hr := httptest.NewRequest(r.method, r.path, body)
	if r.token != "" {
		hr.Header.Set("Authorization", "Bearer "+r.token)
	}
	if r.body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.header {
		hr.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, hr)
	return rec
}

func authed(method, path, body string) req {
	return req{method: method, path: path, body: body, token: testToken}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("response is not valid JSON: %v\nbody: %s", err, rec.Body.String())
	}
	return v
}

func assertProblem(t *testing.T, rec *httptest.ResponseRecorder, status int) problem {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d\nbody: %s", rec.Code, status, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	p := decode[problem](t, rec)
	if p.Status != status {
		t.Errorf("problem.status = %d, want %d", p.Status, status)
	}
	if p.Title != http.StatusText(status) {
		t.Errorf("problem.title = %q, want %q", p.Title, http.StatusText(status))
	}
	if p.Type != "about:blank" {
		t.Errorf("problem.type = %q, want about:blank", p.Type)
	}
	return p
}

// ---- health ----------------------------------------------------------------

func TestHealthOK(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, req{method: http.MethodGet, path: "/healthz"}) // no token: public
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decode[map[string]string](t, rec); got["status"] != "ok" {
		t.Fatalf("body = %v", got)
	}
}

func TestHealthDatabaseDown(t *testing.T) {
	fs := newFakeStore()
	fs.pingErr = errors.New("connection refused")
	h := newTestServer(t, fs, "")
	rec := do(t, h, req{method: http.MethodGet, path: "/healthz"})
	p := assertProblem(t, rec, http.StatusServiceUnavailable)
	if strings.Contains(p.Detail, "connection refused") {
		t.Errorf("internal error text leaked to the client: %q", p.Detail)
	}
}

func TestHealthRejectsWrongMethod(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, req{method: http.MethodPost, path: "/healthz"})
	assertProblem(t, rec, http.StatusMethodNotAllowed)
	if rec.Header().Get("Allow") == "" {
		t.Error("405 must carry an Allow header")
	}
}

// ---- auth ------------------------------------------------------------------

func TestAuthRequiredOnV1Routes(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/v1/notes", ""},
		{http.MethodPost, "/v1/notes", `{"title":"x"}`},
		{http.MethodGet, "/v1/notes/" + validID, ""},
		{http.MethodPut, "/v1/notes/" + validID, `{"title":"x"}`},
	}
	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			rec := do(t, h, req{method: rt.method, path: rt.path, body: rt.body})
			assertProblem(t, rec, http.StatusUnauthorized)
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", got)
			}
		})
	}
}

func TestAuthRejectsBadTokens(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	headers := map[string]string{
		"wrong token":       "Bearer nope",
		"empty token":       "Bearer ",
		"wrong scheme":      "Basic " + testToken,
		"token without sch": testToken,
		"prefix of token":   "Bearer " + testToken[:4],
		"token plus extra":  "Bearer " + testToken + "x",
	}
	for name, header := range headers {
		t.Run(name, func(t *testing.T) {
			rec := do(t, h, req{
				method: http.MethodGet,
				path:   "/v1/notes",
				header: map[string]string{"Authorization": header},
			})
			assertProblem(t, rec, http.StatusUnauthorized)
		})
	}
}

func TestAuthSchemeIsCaseInsensitive(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")
	rec := do(t, h, req{
		method: http.MethodGet,
		path:   "/v1/notes",
		header: map[string]string{"Authorization": "bearer " + testToken},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestUnauthorizedRequestNeverReachesStore(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")
	do(t, h, req{method: http.MethodPost, path: "/v1/notes", body: `{"title":"x"}`})
	if len(fs.notes) != 0 {
		t.Fatal("unauthenticated create reached the store")
	}
}

// ---- create ----------------------------------------------------------------

func TestCreateNote(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodPost, "/v1/notes", `{"title":"Groceries","body":"# milk"}`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d\n%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}

	created := decode[createdResponse](t, rec)
	if !uuidV7Pattern.MatchString(created.ID) {
		t.Fatalf("id %q is not a UUIDv7", created.ID)
	}
	if loc := rec.Header().Get("Location"); loc != "/v1/notes/"+created.ID {
		t.Errorf("Location = %q", loc)
	}

	stored, ok := fs.notes[created.ID]
	if !ok {
		t.Fatal("note was not stored under the returned id")
	}
	if stored.Title != "Groceries" || stored.Body != "# milk" {
		t.Errorf("stored = %+v", stored)
	}
}

func TestCreateNoteBodyDefaultsToEmpty(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")
	rec := do(t, h, authed(http.MethodPost, "/v1/notes", `{"title":"Only title"}`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d", rec.Code)
	}
	id := decode[createdResponse](t, rec).ID
	if fs.notes[id].Body != "" {
		t.Errorf("body = %q, want empty", fs.notes[id].Body)
	}
}

func TestCreateNotePreservesMarkdownAndUnicode(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")
	body := `{"title":"日本語 <b>&</b>","body":"a < b && c > d\n\n[[link]]"}`
	rec := do(t, h, authed(http.MethodPost, "/v1/notes", body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d", rec.Code)
	}
	id := decode[createdResponse](t, rec).ID

	get := do(t, h, authed(http.MethodGet, "/v1/notes/"+id, ""))
	escapedLT := string([]byte{'\\', 'u', '0', '0', '3', 'c'}) // the six characters <
	if strings.Contains(get.Body.String(), escapedLT) {
		t.Errorf("HTML characters should not be escaped in output: %s", get.Body.String())
	}
	n := decode[note.Note](t, get)
	if n.Title != "日本語 <b>&</b>" || n.Body != "a < b && c > d\n\n[[link]]" {
		t.Errorf("round trip changed content: %+v", n)
	}
}

func TestCreateNoteValidation(t *testing.T) {
	longTitle := strings.Repeat("a", 256)
	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{"missing title", `{"body":"x"}`, "title"},
		{"empty title", `{"title":""}`, "title"},
		{"null title", `{"title":null}`, "title"},
		{"title too long", `{"title":"` + longTitle + `"}`, "title"},
		{"title NUL", `{"title":"a\u0000b"}`, "title"},
		{"body NUL", `{"title":"t","body":"a\u0000b"}`, "body"},
		{"empty object", `{}`, "title"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			h := newTestServer(t, fs, "")
			rec := do(t, h, authed(http.MethodPost, "/v1/notes", tt.body))
			p := assertProblem(t, rec, http.StatusBadRequest)
			if len(p.Errors) == 0 || p.Errors[0].Field != tt.wantField {
				t.Fatalf("errors = %+v, want first field %q", p.Errors, tt.wantField)
			}
			if len(fs.notes) != 0 {
				t.Error("invalid request must not create a note")
			}
		})
	}
}

func TestCreateNoteMalformedBodies(t *testing.T) {
	tests := map[string]string{
		"not json":         `hello`,
		"truncated json":   `{"title":"x"`,
		"array":            `[]`,
		"string":           `"title"`,
		"unknown field":    `{"title":"x","extra":1}`,
		"wrong title type": `{"title":123}`,
		"wrong body type":  `{"title":"x","body":{}}`,
		"two documents":    `{"title":"x"}{"title":"y"}`,
		"trailing garbage": `{"title":"x"} garbage`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			fs := newFakeStore()
			h := newTestServer(t, fs, "")
			rec := do(t, h, authed(http.MethodPost, "/v1/notes", body))
			assertProblem(t, rec, http.StatusBadRequest)
			if len(fs.notes) != 0 {
				t.Error("malformed request must not create a note")
			}
		})
	}
}

func TestCreateNoteEmptyBody(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, req{method: http.MethodPost, path: "/v1/notes", token: testToken})
	assertProblem(t, rec, http.StatusBadRequest)
}

func TestCreateNoteBodyTooLong(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	body := `{"title":"t","body":"` + strings.Repeat("a", note.BodyMaxLen+1) + `"}`
	rec := do(t, h, authed(http.MethodPost, "/v1/notes", body))
	p := assertProblem(t, rec, http.StatusBadRequest)
	if len(p.Errors) == 0 || p.Errors[0].Field != "body" {
		t.Fatalf("errors = %+v", p.Errors)
	}
}

func TestCreateNoteBodyAtLimitAccepted(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	body := `{"title":"t","body":"` + strings.Repeat("a", note.BodyMaxLen) + `"}`
	rec := do(t, h, authed(http.MethodPost, "/v1/notes", body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201\n%.200s", rec.Code, rec.Body.String())
	}
}

func TestCreateNotePayloadTooLarge(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")
	body := `{"title":"t","body":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	rec := do(t, h, authed(http.MethodPost, "/v1/notes", body))
	assertProblem(t, rec, http.StatusRequestEntityTooLarge)
	if len(fs.notes) != 0 {
		t.Error("oversized request must not create a note")
	}
}

func TestCreateNoteStoreFailureIsGeneric500(t *testing.T) {
	fs := newFakeStore()
	fs.failAll = errors.New("pq: password authentication failed for user kosh")
	h := newTestServer(t, fs, "")
	rec := do(t, h, authed(http.MethodPost, "/v1/notes", `{"title":"x"}`))
	p := assertProblem(t, rec, http.StatusInternalServerError)
	if strings.Contains(p.Detail, "password") {
		t.Errorf("database error leaked to client: %q", p.Detail)
	}
}

// ---- get -------------------------------------------------------------------

func TestGetNote(t *testing.T) {
	fs := newFakeStore()
	created := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	fs.notes[validID] = note.Note{ID: validID, Title: "T", Body: "B", CreatedAt: created, UpdatedAt: created.Add(time.Hour)}
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodGet, "/v1/notes/"+validID, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	raw := decode[map[string]any](t, rec)
	for _, key := range []string{"id", "title", "body", "createdAt", "updatedAt"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("response is missing %q: %v", key, raw)
		}
	}
	if raw["createdAt"] != "2026-12-06T12:00:00Z" || raw["updatedAt"] != "2026-12-06T13:00:00Z" {
		t.Errorf("timestamps = %v / %v", raw["createdAt"], raw["updatedAt"])
	}
}

func TestGetNoteAcceptsUppercaseID(t *testing.T) {
	fs := newFakeStore()
	fs.notes[validID] = note.Note{ID: validID, Title: "T"}
	h := newTestServer(t, fs, "")
	rec := do(t, h, authed(http.MethodGet, "/v1/notes/"+strings.ToUpper(validID), ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestGetNoteNotFound(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, authed(http.MethodGet, "/v1/notes/"+validID, ""))
	assertProblem(t, rec, http.StatusNotFound)
}

func TestGetNoteInvalidID(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	for _, id := range []string{"abc", "123", "not-a-uuid", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b6", "%27%20OR%201=1"} {
		t.Run(id, func(t *testing.T) {
			rec := do(t, h, authed(http.MethodGet, "/v1/notes/"+id, ""))
			p := assertProblem(t, rec, http.StatusBadRequest)
			if len(p.Errors) == 0 || p.Errors[0].Field != "id" {
				t.Errorf("errors = %+v, want an error on id", p.Errors)
			}
		})
	}
}

func TestGetNoteStoreFailure(t *testing.T) {
	fs := newFakeStore()
	fs.failAll = errors.New("boom")
	h := newTestServer(t, fs, "")
	rec := do(t, h, authed(http.MethodGet, "/v1/notes/"+validID, ""))
	assertProblem(t, rec, http.StatusInternalServerError)
}

// ---- update ----------------------------------------------------------------

func TestUpdateNote(t *testing.T) {
	fs := newFakeStore()
	before := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fs.notes[validID] = note.Note{ID: validID, Title: "Old", Body: "old", CreatedAt: before, UpdatedAt: before}
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodPut, "/v1/notes/"+validID, `{"title":"New","body":"new body"}`))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d\n%s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 must have an empty body, got %q", rec.Body.String())
	}

	got := fs.notes[validID]
	if got.Title != "New" || got.Body != "new body" {
		t.Errorf("stored = %+v", got)
	}
	if !got.UpdatedAt.After(before) {
		t.Error("updatedAt was not bumped")
	}
	if !got.CreatedAt.Equal(before) {
		t.Error("createdAt must not change on update")
	}
}

func TestUpdateNoteIsFullReplacement(t *testing.T) {
	fs := newFakeStore()
	fs.notes[validID] = note.Note{ID: validID, Title: "Old", Body: "keep me?"}
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodPut, "/v1/notes/"+validID, `{"title":"New"}`))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if fs.notes[validID].Body != "" {
		t.Errorf("PUT without body should clear it (full replacement), got %q", fs.notes[validID].Body)
	}
}

func TestUpdateNoteIsIdempotent(t *testing.T) {
	fs := newFakeStore()
	fs.notes[validID] = note.Note{ID: validID, Title: "Old"}
	h := newTestServer(t, fs, "")
	for i := 0; i < 3; i++ {
		rec := do(t, h, authed(http.MethodPut, "/v1/notes/"+validID, `{"title":"Same","body":"same"}`))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("attempt %d: status = %d", i, rec.Code)
		}
	}
	if got := fs.notes[validID]; got.Title != "Same" || got.Body != "same" {
		t.Errorf("stored = %+v", got)
	}
}

func TestUpdateNoteNotFound(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, authed(http.MethodPut, "/v1/notes/"+validID, `{"title":"x"}`))
	assertProblem(t, rec, http.StatusNotFound)
}

func TestUpdateNoteInvalidIDBeatsBodyValidation(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, authed(http.MethodPut, "/v1/notes/nope", `{}`))
	p := assertProblem(t, rec, http.StatusBadRequest)
	if len(p.Errors) == 0 || p.Errors[0].Field != "id" {
		t.Errorf("errors = %+v, want id error first", p.Errors)
	}
}

func TestUpdateNoteValidation(t *testing.T) {
	fs := newFakeStore()
	fs.notes[validID] = note.Note{ID: validID, Title: "Keep", Body: "keep"}
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodPut, "/v1/notes/"+validID, `{"title":""}`))
	assertProblem(t, rec, http.StatusBadRequest)
	if got := fs.notes[validID]; got.Title != "Keep" || got.Body != "keep" {
		t.Errorf("invalid update modified the note: %+v", got)
	}
}

func TestUpdateNotePayloadTooLarge(t *testing.T) {
	fs := newFakeStore()
	fs.notes[validID] = note.Note{ID: validID, Title: "Keep"}
	h := newTestServer(t, fs, "")
	body := `{"title":"t","body":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	rec := do(t, h, authed(http.MethodPut, "/v1/notes/"+validID, body))
	assertProblem(t, rec, http.StatusRequestEntityTooLarge)
}

// ---- list ------------------------------------------------------------------

func TestListNotesEnvelope(t *testing.T) {
	fs := newFakeStore()
	ts := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	fs.listResult = note.ListResult{
		Items: []note.Summary{
			{ID: validID, Title: "A", Excerpt: "preview", UpdatedAt: ts},
		},
		Total: 45,
	}
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodGet, "/v1/notes?page=2&limit=20", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d\n%s", rec.Code, rec.Body.String())
	}

	got := decode[map[string]any](t, rec)
	want := map[string]float64{"limit": 20, "currentPage": 2, "totalPages": 3, "totalItems": 45}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	data, ok := got["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("data = %v", got["data"])
	}
	item := data[0].(map[string]any)
	for _, key := range []string{"id", "title", "excerpt", "updatedAt"} {
		if _, ok := item[key]; !ok {
			t.Errorf("summary is missing %q: %v", key, item)
		}
	}
	if _, hasBody := item["body"]; hasBody {
		t.Error("list items must not include the full body")
	}
}

func TestListNotesEmptyResult(t *testing.T) {
	fs := newFakeStore() // zero ListResult: nil items, total 0
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodGet, "/v1/notes", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Errorf(`data must encode as [] not null: %s`, rec.Body.String())
	}
	got := decode[map[string]any](t, rec)
	if got["totalPages"] != float64(0) || got["totalItems"] != float64(0) {
		t.Errorf("empty result: totalPages=%v totalItems=%v, want 0/0", got["totalPages"], got["totalItems"])
	}
	if got["currentPage"] != float64(1) || got["limit"] != float64(20) {
		t.Errorf("defaults: currentPage=%v limit=%v", got["currentPage"], got["limit"])
	}
}

func TestListNotesPassesParamsToStore(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")

	rec := do(t, h, authed(http.MethodGet, "/v1/notes?q=%20meeting%20&page=3&limit=5&sort=title,-updatedAt", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d\n%s", rec.Code, rec.Body.String())
	}
	p := fs.listParams
	if p.Query != "meeting" || p.Page != 3 || p.Limit != 5 {
		t.Errorf("params = %+v", p)
	}
	wantSort := []note.SortField{{Field: note.SortTitle}, {Field: note.SortUpdatedAt, Desc: true}}
	if len(p.Sort) != 2 || p.Sort[0] != wantSort[0] || p.Sort[1] != wantSort[1] {
		t.Errorf("sort = %+v, want %+v", p.Sort, wantSort)
	}
}

func TestListNotesDefaultsPassedToStore(t *testing.T) {
	fs := newFakeStore()
	h := newTestServer(t, fs, "")
	do(t, h, authed(http.MethodGet, "/v1/notes", ""))

	p := fs.listParams
	if p.Query != "" || p.Page != 1 || p.Limit != 20 {
		t.Errorf("params = %+v", p)
	}
	if len(p.Sort) != 1 || p.Sort[0].Field != note.SortUpdatedAt || !p.Sort[0].Desc {
		t.Errorf("default sort = %+v, want -updatedAt", p.Sort)
	}
}

func TestListNotesBadQuery(t *testing.T) {
	tests := map[string]string{
		"page zero":      "page=0",
		"limit too high": "limit=101",
		"limit zero":     "limit=0",
		"bad sort":       "sort=createdAt",
		"duplicate sort": "sort=title,-title",
		"page text":      "page=abc",
		"q too long":     "q=" + strings.Repeat("a", 101),
	}
	for name, qs := range tests {
		t.Run(name, func(t *testing.T) {
			rec := do(t, newTestServer(t, newFakeStore(), ""), authed(http.MethodGet, "/v1/notes?"+qs, ""))
			p := assertProblem(t, rec, http.StatusBadRequest)
			if len(p.Errors) == 0 {
				t.Error("expected field-level errors")
			}
		})
	}
}

func TestListNotesStoreFailure(t *testing.T) {
	fs := newFakeStore()
	fs.failAll = errors.New("boom")
	h := newTestServer(t, fs, "")
	rec := do(t, h, authed(http.MethodGet, "/v1/notes", ""))
	assertProblem(t, rec, http.StatusInternalServerError)
}

// ---- routing ---------------------------------------------------------------

func TestUnknownRouteIsProblemJSON(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	for _, path := range []string{"/", "/nope", "/v1", "/v1/other", "/v1/notes/" + validID + "/extra"} {
		t.Run(path, func(t *testing.T) {
			rec := do(t, h, authed(http.MethodGet, path, ""))
			assertProblem(t, rec, http.StatusNotFound)
		})
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	tests := []struct {
		method, path, allow string
	}{
		{http.MethodDelete, "/v1/notes", "GET, POST"},
		{http.MethodPut, "/v1/notes", "GET, POST"},
		{http.MethodPatch, "/v1/notes/" + validID, "GET, PUT"},
		{http.MethodDelete, "/v1/notes/" + validID, "GET, PUT"},
		{http.MethodPost, "/v1/notes/" + validID, "GET, PUT"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := do(t, h, authed(tt.method, tt.path, ""))
			assertProblem(t, rec, http.StatusMethodNotAllowed)
			if got := rec.Header().Get("Allow"); got != tt.allow {
				t.Errorf("Allow = %q, want %q", got, tt.allow)
			}
		})
	}
}

// ---- CORS ------------------------------------------------------------------

func TestCORSPreflight(t *testing.T) {
	h := newTestServer(t, newFakeStore(), testOrigin)
	rec := do(t, h, req{
		method: http.MethodOptions,
		path:   "/v1/notes/" + validID, // no token: preflight must not need auth
		header: map[string]string{
			"Origin":                         testOrigin,
			"Access-Control-Request-Method":  "PUT",
			"Access-Control-Request-Headers": "authorization,content-type",
		},
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	hdr := rec.Header()
	if got := hdr.Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("Allow-Origin = %q", got)
	}
	for _, m := range []string{"GET", "POST", "PUT", "OPTIONS"} {
		if !strings.Contains(hdr.Get("Access-Control-Allow-Methods"), m) {
			t.Errorf("Allow-Methods %q is missing %s", hdr.Get("Access-Control-Allow-Methods"), m)
		}
	}
	for _, name := range []string{"Authorization", "Content-Type"} {
		if !strings.Contains(hdr.Get("Access-Control-Allow-Headers"), name) {
			t.Errorf("Allow-Headers %q is missing %s", hdr.Get("Access-Control-Allow-Headers"), name)
		}
	}
	if hdr.Get("Access-Control-Max-Age") == "" {
		t.Error("preflight responses should be cacheable (Max-Age)")
	}
}

func TestCORSHeadersOnActualResponses(t *testing.T) {
	h := newTestServer(t, newFakeStore(), testOrigin)

	rec := do(t, h, req{
		method: http.MethodGet,
		path:   "/v1/notes",
		token:  testToken,
		header: map[string]string{"Origin": testOrigin},
	})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, testOrigin)
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Expose-Headers"), "Location") {
		t.Error("Location must be exposed so the browser can read it after POST")
	}
	if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Origin") {
		t.Error("responses must send Vary: Origin")
	}
}

func TestCORSHeadersAlsoOnErrors(t *testing.T) {
	h := newTestServer(t, newFakeStore(), testOrigin)
	rec := do(t, h, req{
		method: http.MethodGet,
		path:   "/v1/notes", // no token -> 401, but the browser must still be able to read it
		header: map[string]string{"Origin": testOrigin},
	})
	assertProblem(t, rec, http.StatusUnauthorized)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("401 response lacks Allow-Origin, got %q", got)
	}
}

func TestCORSRejectsOtherOrigins(t *testing.T) {
	h := newTestServer(t, newFakeStore(), testOrigin)
	for _, origin := range []string{
		"https://evil.example.com",
		"http://kosh.example.com",       // wrong scheme
		"https://kosh.example.com:8443", // wrong port
		"https://kosh.example.com.evil.io",
		"null",
	} {
		t.Run(origin, func(t *testing.T) {
			rec := do(t, h, req{
				method: http.MethodGet,
				path:   "/v1/notes",
				token:  testToken,
				header: map[string]string{"Origin": origin},
			})
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("Allow-Origin = %q for foreign origin, want none", got)
			}

			pre := do(t, h, req{
				method: http.MethodOptions,
				path:   "/v1/notes",
				header: map[string]string{"Origin": origin, "Access-Control-Request-Method": "GET"},
			})
			if got := pre.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("preflight Allow-Origin = %q for foreign origin, want none", got)
			}
		})
	}
}

func TestCORSDisabledWhenNoOriginConfigured(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, req{
		method: http.MethodGet,
		path:   "/v1/notes",
		token:  testToken,
		header: map[string]string{"Origin": testOrigin},
	})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Allow-Origin = %q, want none when CORS is not configured", got)
	}
}

func TestCORSNeverUsesWildcard(t *testing.T) {
	h := newTestServer(t, newFakeStore(), testOrigin)
	rec := do(t, h, req{method: http.MethodGet, path: "/healthz", header: map[string]string{"Origin": testOrigin}})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got == "*" {
		t.Error("wildcard origin must never be used with bearer auth")
	}
}

// ---- hardening -------------------------------------------------------------

func TestPanicBecomesProblem500(t *testing.T) {
	h := newTestServer(t, panicStore{}, "")
	rec := do(t, h, req{method: http.MethodGet, path: "/healthz"})
	p := assertProblem(t, rec, http.StatusInternalServerError)
	if strings.Contains(p.Detail, "kaboom") {
		t.Errorf("panic value leaked to client: %q", p.Detail)
	}
}

type panicStore struct{ note.Store }

func (panicStore) Ping(context.Context) error { panic("kaboom") }

func TestResponsesAreNotCacheable(t *testing.T) {
	h := newTestServer(t, newFakeStore(), "")
	rec := do(t, h, authed(http.MethodGet, "/v1/notes", ""))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}
