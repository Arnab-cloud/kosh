package note

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Input is a validated create/update payload.
type Input struct {
	Title string
	Body  string
}

// ValidateInput checks a create/update payload against the contract.
// title is required (1..255 characters); body is optional and defaults to "".
// Lengths are counted in characters (Unicode code points), as JSON Schema does.
// NUL characters are rejected because Postgres text cannot store them.
func ValidateInput(title, body *string) (Input, []FieldError) {
	var (
		in   Input
		errs []FieldError
	)

	switch {
	case title == nil:
		errs = append(errs, FieldError{Field: "title", Message: "is required"})
	default:
		n := utf8.RuneCountInString(*title)
		switch {
		case n < 1 || n > TitleMaxLen:
			errs = append(errs, FieldError{
				Field:   "title",
				Message: fmt.Sprintf("must be between 1 and %d characters", TitleMaxLen),
			})
		case strings.ContainsRune(*title, 0):
			errs = append(errs, FieldError{Field: "title", Message: "must not contain NUL characters"})
		default:
			in.Title = *title
		}
	}

	if body != nil {
		switch {
		case utf8.RuneCountInString(*body) > BodyMaxLen:
			errs = append(errs, FieldError{
				Field:   "body",
				Message: fmt.Sprintf("must be at most %d characters", BodyMaxLen),
			})
		case strings.ContainsRune(*body, 0):
			errs = append(errs, FieldError{Field: "body", Message: "must not contain NUL characters"})
		default:
			in.Body = *body
		}
	}

	return in, errs
}

// ParseListQuery validates the q, page, limit and sort query parameters.
// Absent or empty parameters take their contract defaults.
func ParseListQuery(v url.Values) (ListParams, []FieldError) {
	p := ListParams{Page: DefaultPage, Limit: DefaultLimit}
	var errs []FieldError

	q := strings.TrimSpace(v.Get("q"))
	switch {
	case utf8.RuneCountInString(q) > SearchMaxLen:
		errs = append(errs, FieldError{
			Field:   "q",
			Message: fmt.Sprintf("must be at most %d characters", SearchMaxLen),
		})
	case strings.ContainsRune(q, 0):
		errs = append(errs, FieldError{Field: "q", Message: "must not contain NUL characters"})
	default:
		p.Query = q
	}

	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			errs = append(errs, FieldError{Field: "page", Message: "must be an integer >= 1"})
		} else {
			p.Page = n
		}
	}

	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > MaxLimit {
			errs = append(errs, FieldError{
				Field:   "limit",
				Message: fmt.Sprintf("must be an integer between 1 and %d", MaxLimit),
			})
		} else {
			p.Limit = n
		}
	}

	sort, err := ParseSort(v.Get("sort"))
	if err != nil {
		errs = append(errs, FieldError{Field: "sort", Message: err.Error()})
	} else {
		p.Sort = sort
	}

	return p, errs
}

// ParseSort parses a comma-separated sort expression such as "title,-updatedAt".
// An empty expression yields the default, newest first. Unknown fields and
// duplicate fields are rejected.
func ParseSort(raw string) ([]SortField, error) {
	if raw == "" {
		return []SortField{{Field: SortUpdatedAt, Desc: true}}, nil
	}

	parts := strings.Split(raw, ",")
	out := make([]SortField, 0, len(parts))
	seen := make(map[string]bool, len(parts))

	for _, part := range parts {
		desc := strings.HasPrefix(part, "-")
		name := strings.TrimPrefix(part, "-")

		if name != SortUpdatedAt && name != SortTitle {
			return nil, fmt.Errorf("unknown sort field %q (allowed: %s, %s)", name, SortUpdatedAt, SortTitle)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate sort field %q", name)
		}
		seen[name] = true
		out = append(out, SortField{Field: name, Desc: desc})
	}
	return out, nil
}

// EscapeLike escapes the LIKE/ILIKE wildcard characters in s so user input is
// matched literally. Pair it with ESCAPE '\' in the SQL.
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
