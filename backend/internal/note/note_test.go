package note

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func strp(s string) *string { return &s }

func TestValidateInput(t *testing.T) {
	longTitle := strings.Repeat("a", TitleMaxLen)
	tooLongTitle := strings.Repeat("a", TitleMaxLen+1)
	// 255 multi-byte characters must pass: limits count characters, not bytes.
	unicodeTitle := strings.Repeat("é", TitleMaxLen)
	maxBody := strings.Repeat("b", BodyMaxLen)
	tooLongBody := strings.Repeat("b", BodyMaxLen+1)

	tests := []struct {
		name       string
		title      *string
		body       *string
		wantTitle  string
		wantBody   string
		wantFields []string
	}{
		{name: "title only", title: strp("Hello"), wantTitle: "Hello", wantBody: ""},
		{name: "title and body", title: strp("Hello"), body: strp("# hi"), wantTitle: "Hello", wantBody: "# hi"},
		{name: "empty body allowed", title: strp("Hello"), body: strp(""), wantTitle: "Hello"},
		{name: "max length title", title: &longTitle, wantTitle: longTitle},
		{name: "multibyte title at limit", title: &unicodeTitle, wantTitle: unicodeTitle},
		{name: "max length body", title: strp("t"), body: &maxBody, wantTitle: "t", wantBody: maxBody},
		{name: "missing title", title: nil, wantFields: []string{"title"}},
		{name: "empty title", title: strp(""), wantFields: []string{"title"}},
		{name: "title too long", title: &tooLongTitle, wantFields: []string{"title"}},
		{name: "title with NUL", title: strp("a\x00b"), wantFields: []string{"title"}},
		{name: "body too long", title: strp("t"), body: &tooLongBody, wantFields: []string{"body"}},
		{name: "body with NUL", title: strp("t"), body: strp("a\x00b"), wantFields: []string{"body"}},
		{name: "both invalid", title: strp(""), body: strp("a\x00"), wantFields: []string{"title", "body"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in, errs := ValidateInput(tt.title, tt.body)

			var gotFields []string
			for _, e := range errs {
				gotFields = append(gotFields, e.Field)
				if e.Message == "" {
					t.Errorf("field error for %q has empty message", e.Field)
				}
			}
			if !reflect.DeepEqual(gotFields, tt.wantFields) {
				t.Fatalf("error fields = %v, want %v", gotFields, tt.wantFields)
			}
			if len(errs) == 0 && (in.Title != tt.wantTitle || in.Body != tt.wantBody) {
				t.Fatalf("input = %+v, want title=%q body=%q", in, tt.wantTitle, tt.wantBody)
			}
		})
	}
}

func TestParseSort(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    []SortField
		wantErr bool
	}{
		{"default", "", []SortField{{SortUpdatedAt, true}}, false},
		{"updatedAt asc", "updatedAt", []SortField{{SortUpdatedAt, false}}, false},
		{"updatedAt desc", "-updatedAt", []SortField{{SortUpdatedAt, true}}, false},
		{"title asc", "title", []SortField{{SortTitle, false}}, false},
		{"multiple", "title,-updatedAt", []SortField{{SortTitle, false}, {SortUpdatedAt, true}}, false},
		{"unknown field", "createdAt", nil, true},
		{"sql injection attempt", "title; DROP TABLE notes", nil, true},
		{"duplicate same direction", "title,title", nil, true},
		{"duplicate opposite direction", "title,-title", nil, true},
		{"trailing comma", "title,", nil, true},
		{"leading comma", ",title", nil, true},
		{"double dash", "--title", nil, true},
		{"wrong case", "Title", nil, true},
		{"whitespace", "title, -updatedAt", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSort(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseListQueryDefaults(t *testing.T) {
	p, errs := ParseListQuery(url.Values{})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := ListParams{
		Page:  1,
		Limit: 20,
		Sort:  []SortField{{SortUpdatedAt, true}},
	}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("got %+v, want %+v", p, want)
	}
}

func TestParseListQueryValues(t *testing.T) {
	v := url.Values{}
	v.Set("q", "  groceries ")
	v.Set("page", "3")
	v.Set("limit", "50")
	v.Set("sort", "title,-updatedAt")

	p, errs := ParseListQuery(v)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := ListParams{
		Query: "groceries",
		Page:  3,
		Limit: 50,
		Sort:  []SortField{{SortTitle, false}, {SortUpdatedAt, true}},
	}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("got %+v, want %+v", p, want)
	}
}

func TestParseListQueryErrors(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"page zero", "page", "0"},
		{"page negative", "page", "-1"},
		{"page text", "page", "abc"},
		{"page float", "page", "1.5"},
		{"page overflow", "page", "99999999999999999999999"},
		{"limit zero", "limit", "0"},
		{"limit too big", "limit", "101"},
		{"limit text", "limit", "ten"},
		{"sort unknown", "sort", "nope"},
		{"sort duplicate", "sort", "title,-title"},
		{"q too long", "q", strings.Repeat("x", SearchMaxLen+1)},
		{"q with NUL", "q", "a\x00b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := url.Values{}
			v.Set(tt.key, tt.value)
			_, errs := ParseListQuery(v)
			if len(errs) != 1 || errs[0].Field != tt.key {
				t.Fatalf("errs = %+v, want exactly one error on %q", errs, tt.key)
			}
		})
	}
}

func TestParseListQueryBoundaries(t *testing.T) {
	v := url.Values{}
	v.Set("limit", "100")
	v.Set("page", "1")
	v.Set("q", strings.Repeat("é", SearchMaxLen)) // exactly 100 characters, 200 bytes
	if _, errs := ParseListQuery(v); len(errs) != 0 {
		t.Fatalf("boundary values should be valid, got %v", errs)
	}

	v.Set("limit", "1")
	if _, errs := ParseListQuery(v); len(errs) != 0 {
		t.Fatalf("limit=1 should be valid, got %v", errs)
	}
}

func TestParseListQueryBlankSearchMeansNoFilter(t *testing.T) {
	v := url.Values{}
	v.Set("q", "    ")
	p, errs := ParseListQuery(v)
	if len(errs) != 0 || p.Query != "" {
		t.Fatalf("blank q should be no filter, got %+v / %v", p, errs)
	}
}

func TestParseListQueryReportsEveryBadField(t *testing.T) {
	v := url.Values{}
	v.Set("page", "0")
	v.Set("limit", "0")
	v.Set("sort", "bad")
	_, errs := ParseListQuery(v)
	if len(errs) != 3 {
		t.Fatalf("want 3 errors, got %+v", errs)
	}
}

func TestEscapeLike(t *testing.T) {
	tests := map[string]string{
		"plain":      "plain",
		"100%":       `100\%`,
		"a_b":        `a\_b`,
		`back\slash`: `back\\slash`,
		`%_\`:        `\%\_\\`,
		"":           "",
	}
	for in, want := range tests {
		if got := EscapeLike(in); got != want {
			t.Errorf("EscapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTotalPages(t *testing.T) {
	tests := []struct{ total, limit, want int }{
		{0, 20, 0},
		{1, 20, 1},
		{20, 20, 1},
		{21, 20, 2},
		{100, 7, 15},
		{5, 0, 0},
		{-1, 20, 0},
	}
	for _, tt := range tests {
		if got := TotalPages(tt.total, tt.limit); got != tt.want {
			t.Errorf("TotalPages(%d, %d) = %d, want %d", tt.total, tt.limit, got, tt.want)
		}
	}
}

func TestExcerpt(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"plain text", "Just some text.", "Just some text."},
		{"heading", "# Title\n\nParagraph here.", "Title Paragraph here."},
		{"deep heading", "###### Tiny\nbody", "Tiny body"},
		{"bold and italic", "This is **bold** and *italic* and ~~gone~~.", "This is bold and italic and gone."},
		{"inline code", "Use `go test` now", "Use go test now"},
		{"link", "See [the docs](https://example.com/x) please", "See the docs please"},
		{"image keeps alt text", "![diagram](a.png) shows it", "diagram shows it"},
		{"wiki link", "Related: [[Other Note]] and [[target|alias]]", "Related: Other Note and alias"},
		{"bullet list", "- one\n- two\n* three\n+ four", "one two three four"},
		{"numbered list", "1. one\n2) two", "one two"},
		{"blockquote", "> quoted\n> text", "quoted text"},
		{"html tags", "a <b>bold</b> <br/> move", "a bold move"},
		{"comparison not html", "if a < b and c > d", "if a < b and c > d"},
		{"code fence markers dropped", "```go\nfmt.Println()\n```\nafter", "fmt.Println() after"},
		{"whitespace collapsed", "a\n\n\n  b\t\tc", "a b c"},
		{"snake_case preserved", "use snake_case here", "use snake_case here"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Excerpt(tt.in); got != tt.want {
				t.Errorf("Excerpt(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestExcerptTruncation(t *testing.T) {
	long := strings.Repeat("word ", 100)
	got := Excerpt(long)
	if n := utf8.RuneCountInString(got); n > ExcerptMaxLen {
		t.Fatalf("excerpt has %d characters, max %d", n, ExcerptMaxLen)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("truncated excerpt should end with an ellipsis, got %q", got)
	}
	if strings.Contains(got, " …") {
		t.Errorf("no space should precede the ellipsis, got %q", got)
	}

	exact := strings.Repeat("a", ExcerptMaxLen)
	if got := Excerpt(exact); got != exact {
		t.Errorf("text of exactly %d characters must not be truncated", ExcerptMaxLen)
	}

	over := strings.Repeat("a", ExcerptMaxLen+1)
	got = Excerpt(over)
	if n := utf8.RuneCountInString(got); n != ExcerptMaxLen {
		t.Errorf("truncated length = %d, want %d", n, ExcerptMaxLen)
	}
}

func TestExcerptIsRuneSafe(t *testing.T) {
	in := strings.Repeat("日本語", 200)
	got := Excerpt(in)
	if !utf8.ValidString(got) {
		t.Fatalf("excerpt is not valid UTF-8: %q", got)
	}
	if n := utf8.RuneCountInString(got); n > ExcerptMaxLen {
		t.Fatalf("excerpt has %d characters, max %d", n, ExcerptMaxLen)
	}
}

func TestExcerptHandlesHugeBody(t *testing.T) {
	in := "# Heading\n" + strings.Repeat("lorem ipsum ", 200_000)
	got := Excerpt(in)
	if n := utf8.RuneCountInString(got); n == 0 || n > ExcerptMaxLen {
		t.Fatalf("unexpected excerpt length %d", n)
	}
	if !strings.HasPrefix(got, "Heading lorem") {
		t.Errorf("unexpected excerpt start: %q", got)
	}
}
