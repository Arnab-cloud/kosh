package ids

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var v7Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewV7Format(t *testing.T) {
	for i := 0; i < 200; i++ {
		id, err := NewV7()
		if err != nil {
			t.Fatalf("NewV7: %v", err)
		}
		if !v7Pattern.MatchString(id) {
			t.Fatalf("id %q is not a valid UUIDv7", id)
		}
	}
}

func TestNewV7EmbedsTimestamp(t *testing.T) {
	at := time.UnixMilli(1_760_000_000_123)
	id, err := NewV7At(at)
	if err != nil {
		t.Fatal(err)
	}
	// The first 48 bits are the millisecond timestamp: hex chars 0-7 and 9-12.
	got := strings.ReplaceAll(id[:13], "-", "")
	want := formatMillis(uint64(at.UnixMilli()))
	if got != want {
		t.Fatalf("timestamp prefix = %s, want %s", got, want)
	}
}

func formatMillis(ms uint64) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 12)
	for i := 11; i >= 0; i-- {
		out[i] = digits[ms&0xf]
		ms >>= 4
	}
	return string(out)
}

func TestNewV7SortsByTime(t *testing.T) {
	base := time.UnixMilli(1_760_000_000_000)
	prev := ""
	for i := 0; i < 50; i++ {
		id, err := NewV7At(base.Add(time.Duration(i) * time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		if prev != "" && id <= prev {
			t.Fatalf("ids not increasing across milliseconds: %s then %s", prev, id)
		}
		prev = id
	}
}

func TestNewV7Unique(t *testing.T) {
	seen := make(map[string]struct{}, 5000)
	for i := 0; i < 5000; i++ {
		id, err := NewV7()
		if err != nil {
			t.Fatal(err)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate id generated: %s", id)
		}
		seen[id] = struct{}{}
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   string
		wantOK bool
	}{
		{"valid lowercase", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60", true},
		{"valid uppercase is normalised", "0193A5C2-7C1E-7B1A-9D5E-3F2A8E1C4B60", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b60", true},
		{"other versions are accepted", "550e8400-e29b-41d4-a716-446655440000", "550e8400-e29b-41d4-a716-446655440000", true},
		{"empty", "", "", false},
		{"too short", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b6", "", false},
		{"too long", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b600", "", false},
		{"no hyphens", "0193a5c27c1e7b1a9d5e3f2a8e1c4b60aaaa", "", false},
		{"misplaced hyphen", "0193a5c27-c1e-7b1a-9d5e-3f2a8e1c4b60", "", false},
		{"non hex", "0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b6g", "", false},
		{"braces", "{0193a5c2-7c1e-7b1a-9d5e-3f2a8e1c4b6}", "", false},
		{"sql injection attempt", "' OR 1=1; --aaaaaaaaaaaaaaaaaaaaaaaaaaa", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Parse(tt.in)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("Parse(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
