package store

import (
	"testing"

	"github.com/Arnab-cloud/kosh/backend/internal/note"
)

func TestOrderBy(t *testing.T) {
	tests := []struct {
		name    string
		sort    []note.SortField
		want    string
		wantErr bool
	}{
		{"empty falls back to newest first", nil, "updated_at DESC, notes.id DESC", false},
		{"updatedAt desc", []note.SortField{{Field: note.SortUpdatedAt, Desc: true}}, "updated_at DESC, notes.id DESC", false},
		{"updatedAt asc", []note.SortField{{Field: note.SortUpdatedAt}}, "updated_at ASC, notes.id DESC", false},
		{"title asc", []note.SortField{{Field: note.SortTitle}}, "title ASC, notes.id DESC", false},
		{
			"multiple fields keep order",
			[]note.SortField{{Field: note.SortTitle}, {Field: note.SortUpdatedAt, Desc: true}},
			"title ASC, updated_at DESC, notes.id DESC",
			false,
		},
		{"unknown field is rejected", []note.SortField{{Field: "body"}}, "", true},
		{"injection attempt is rejected", []note.SortField{{Field: "title; DROP TABLE notes"}}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := orderBy(tt.sort)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("orderBy = %q, want %q", got, tt.want)
			}
		})
	}
}
