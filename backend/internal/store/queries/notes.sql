-- All SQL used by the application. After editing, run `task backend:gen`.
--
-- Conventions
--   * ids are exposed to Go as text (id::text) so the rest of the code keeps
--     using plain strings. Casts also make sqlc generate non-nullable types.
--   * ORDER BY uses notes.id (qualified): the SELECT list contains an output
--     column called "id" (the text cast) and a bare "id" in ORDER BY would
--     bind to that text column instead of the uuid primary key.
--   * Search is `ILIKE`, i.e. case-insensitive, and is served by the pg_trgm
--     GIN index notes_title_trgm_idx. The caller escapes %, _ and \ in the
--     user's text (backslash is ILIKE's default escape character).
--   * Title ordering is case-insensitive: it sorts on lower(title).

-- name: Ping :one
SELECT 1::int AS ok;

-- name: CreateNote :exec
INSERT INTO notes (id, title, body)
VALUES (sqlc.arg(id), sqlc.arg(title), sqlc.arg(body));

-- name: GetNote :one
SELECT id::text AS id, title, body, created_at, updated_at
FROM notes
WHERE id = sqlc.arg(id)::uuid;

-- name: UpdateNote :execrows
UPDATE notes
SET title = sqlc.arg(title),
    body = sqlc.arg(body),
    updated_at = now()
WHERE id = sqlc.arg(id)::uuid;

-- name: CountNotes :one
SELECT count(*) FROM notes;

-- name: CountSearchNotes :one
SELECT count(*)
FROM notes
WHERE notes.title ILIKE sqlc.arg(pattern)::text;

-- Default listing (newest first). A dedicated, static query so Postgres can
-- walk notes_updated_at_idx instead of sorting the table.
-- name: ListNotesByUpdatedAtDesc :many
SELECT notes.id::text AS id,
       notes.title,
       left(notes.body, sqlc.arg(excerpt_chars)::int)::text AS body_head,
       notes.updated_at
FROM notes
ORDER BY notes.updated_at DESC, notes.id DESC
LIMIT sqlc.arg(page_limit)::bigint OFFSET sqlc.arg(page_offset)::bigint;

-- Any other ordering: up to two sort keys. sqlc has no dynamic SQL, so each key
-- is expressed as four CASE terms (field x direction); only the term matching
-- the requested key yields a value, the others are NULL for every row and
-- therefore do not affect the order. sort*_field is 'title' or 'updatedAt'
-- ('' when unused).
-- name: ListNotesSorted :many
SELECT notes.id::text AS id,
       notes.title,
       left(notes.body, sqlc.arg(excerpt_chars)::int)::text AS body_head,
       notes.updated_at
FROM notes
ORDER BY
    CASE WHEN sqlc.arg(sort1_field)::text = 'title'     AND NOT sqlc.arg(sort1_desc)::bool THEN lower(notes.title) END ASC,
    CASE WHEN sqlc.arg(sort1_field)::text = 'title'     AND     sqlc.arg(sort1_desc)::bool THEN lower(notes.title) END DESC,
    CASE WHEN sqlc.arg(sort1_field)::text = 'updatedAt' AND NOT sqlc.arg(sort1_desc)::bool THEN notes.updated_at END ASC,
    CASE WHEN sqlc.arg(sort1_field)::text = 'updatedAt' AND     sqlc.arg(sort1_desc)::bool THEN notes.updated_at END DESC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'title'     AND NOT sqlc.arg(sort2_desc)::bool THEN lower(notes.title) END ASC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'title'     AND     sqlc.arg(sort2_desc)::bool THEN lower(notes.title) END DESC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'updatedAt' AND NOT sqlc.arg(sort2_desc)::bool THEN notes.updated_at END ASC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'updatedAt' AND     sqlc.arg(sort2_desc)::bool THEN notes.updated_at END DESC,
    notes.id DESC
LIMIT sqlc.arg(page_limit)::bigint OFFSET sqlc.arg(page_offset)::bigint;

-- name: SearchNotesByUpdatedAtDesc :many
SELECT notes.id::text AS id,
       notes.title,
       left(notes.body, sqlc.arg(excerpt_chars)::int)::text AS body_head,
       notes.updated_at
FROM notes
WHERE notes.title ILIKE sqlc.arg(pattern)::text
ORDER BY notes.updated_at DESC, notes.id DESC
LIMIT sqlc.arg(page_limit)::bigint OFFSET sqlc.arg(page_offset)::bigint;

-- name: SearchNotesSorted :many
SELECT notes.id::text AS id,
       notes.title,
       left(notes.body, sqlc.arg(excerpt_chars)::int)::text AS body_head,
       notes.updated_at
FROM notes
WHERE notes.title ILIKE sqlc.arg(pattern)::text
ORDER BY
    CASE WHEN sqlc.arg(sort1_field)::text = 'title'     AND NOT sqlc.arg(sort1_desc)::bool THEN lower(notes.title) END ASC,
    CASE WHEN sqlc.arg(sort1_field)::text = 'title'     AND     sqlc.arg(sort1_desc)::bool THEN lower(notes.title) END DESC,
    CASE WHEN sqlc.arg(sort1_field)::text = 'updatedAt' AND NOT sqlc.arg(sort1_desc)::bool THEN notes.updated_at END ASC,
    CASE WHEN sqlc.arg(sort1_field)::text = 'updatedAt' AND     sqlc.arg(sort1_desc)::bool THEN notes.updated_at END DESC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'title'     AND NOT sqlc.arg(sort2_desc)::bool THEN lower(notes.title) END ASC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'title'     AND     sqlc.arg(sort2_desc)::bool THEN lower(notes.title) END DESC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'updatedAt' AND NOT sqlc.arg(sort2_desc)::bool THEN notes.updated_at END ASC,
    CASE WHEN sqlc.arg(sort2_field)::text = 'updatedAt' AND     sqlc.arg(sort2_desc)::bool THEN notes.updated_at END DESC,
    notes.id DESC
LIMIT sqlc.arg(page_limit)::bigint OFFSET sqlc.arg(page_offset)::bigint;
