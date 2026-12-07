package store

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Arnab-cloud/kosh/backend/internal/note"
)

func TestNewSortArgs(t *testing.T) {
	tests := []struct {
		name    string
		sort    []note.SortField
		want    sortArgs
		wantErr string
	}{
		{
			name: "empty means newest first",
			want: sortArgs{field1: "updatedAt", desc1: true, newestFirst: true},
		},
		{
			name: "updatedAt desc is the index-friendly default",
			sort: []note.SortField{{Field: note.SortUpdatedAt, Desc: true}},
			want: sortArgs{field1: "updatedAt", desc1: true, newestFirst: true},
		},
		{
			name: "updatedAt asc uses the generic query",
			sort: []note.SortField{{Field: note.SortUpdatedAt}},
			want: sortArgs{field1: "updatedAt"},
		},
		{
			name: "title asc",
			sort: []note.SortField{{Field: note.SortTitle}},
			want: sortArgs{field1: "title"},
		},
		{
			name: "title desc",
			sort: []note.SortField{{Field: note.SortTitle, Desc: true}},
			want: sortArgs{field1: "title", desc1: true},
		},
		{
			name: "two keys keep their order",
			sort: []note.SortField{{Field: note.SortTitle}, {Field: note.SortUpdatedAt, Desc: true}},
			want: sortArgs{field1: "title", field2: "updatedAt", desc2: true},
		},
		{
			name: "updatedAt desc followed by another key is not the fast path",
			sort: []note.SortField{{Field: note.SortUpdatedAt, Desc: true}, {Field: note.SortTitle}},
			want: sortArgs{field1: "updatedAt", desc1: true, field2: "title"},
		},
		{name: "unknown field", sort: []note.SortField{{Field: "body"}}, wantErr: "unsupported sort field"},
		{name: "injection attempt", sort: []note.SortField{{Field: "title; DROP TABLE notes"}}, wantErr: "unsupported sort field"},
		{name: "unknown second field", sort: []note.SortField{{Field: note.SortTitle}, {Field: "id"}}, wantErr: "unsupported sort field"},
		{
			name:    "duplicate field",
			sort:    []note.SortField{{Field: note.SortTitle}, {Field: note.SortTitle, Desc: true}},
			wantErr: "duplicate",
		},
		{
			name: "too many keys",
			sort: []note.SortField{
				{Field: note.SortTitle}, {Field: note.SortUpdatedAt}, {Field: note.SortTitle},
			},
			wantErr: "at most 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newSortArgs(tt.sort)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("newSortArgs = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// The field names handed to SQL must be the literals written in the CASE terms
// of queries/notes.sql.
func TestSortFieldNamesMatchSQL(t *testing.T) {
	if note.SortTitle != "title" || note.SortUpdatedAt != "updatedAt" {
		t.Fatalf("sort field names changed (%q, %q); update the CASE terms in queries/notes.sql",
			note.SortTitle, note.SortUpdatedAt)
	}
}

func TestLikePattern(t *testing.T) {
	tests := map[string]string{
		"meeting":    "%meeting%",
		"MeEtInG":    "%MeEtInG%", // case is the database's job (ILIKE), not ours
		"100%":       `%100\%%`,
		"snake_case": `%snake\_case%`,
		`back\slash`: `%back\\slash%`,
		"日本語":        "%日本語%",
		"":           "%%",
	}
	for in, want := range tests {
		if got := likePattern(in); got != want {
			t.Errorf("likePattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseUUID(t *testing.T) {
	const id = "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60"
	u, err := parseUUID(id)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Valid {
		t.Fatal("uuid should be valid")
	}
	if got, _ := u.Value(); got != id {
		t.Errorf("round trip = %v, want %s", got, id)
	}

	for _, bad := range []string{"", "nope", "0193a5c2-7c1e-7b1a-9d5e", "g193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60"} {
		if _, err := parseUUID(bad); err == nil {
			t.Errorf("parseUUID(%q) should fail", bad)
		}
	}
}

func TestSummaryBuildsExcerptFromBodyHead(t *testing.T) {
	updated := pgtype.Timestamptz{Valid: true}
	got := summary("id-1", "Title", "# Heading\n\nSome **bold** text", updated)
	if got.ID != "id-1" || got.Title != "Title" {
		t.Errorf("summary = %+v", got)
	}
	if got.Excerpt != "Heading Some bold text" {
		t.Errorf("Excerpt = %q", got.Excerpt)
	}
}

func TestSummariesIsNeverNil(t *testing.T) {
	out := summaries([]int(nil), func(int) note.Summary { return note.Summary{} })
	if out == nil {
		t.Error("summaries must return a non-nil slice so the API renders [] not null")
	}
}
