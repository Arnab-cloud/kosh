package note

import (
	"regexp"
	"strings"
	"unicode"
)

// excerptSourceRunes caps how much of a body is processed. The store already
// fetches only a prefix; this keeps Excerpt cheap for any caller.
const excerptSourceRunes = 2000

var (
	reFence   = regexp.MustCompile("(?m)^[ \t]*(?:```|~~~).*$")
	reImage   = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	reWiki    = regexp.MustCompile(`\[\[([^\]|]*)(?:\|([^\]]*))?\]\]`)
	reLink    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reHeading = regexp.MustCompile(`(?m)^[ \t]{0,3}#{1,6}[ \t]+`)
	reQuote   = regexp.MustCompile(`(?m)^[ \t]*>+[ \t]?`)
	reList    = regexp.MustCompile(`(?m)^[ \t]*(?:[-*+]|\d+[.)])[ \t]+`)
	reHTML    = regexp.MustCompile(`</?[A-Za-z][^>\n]*>`)
	reEmph    = regexp.MustCompile("[*`~]+|__")
)

// Excerpt derives a plain-text preview (at most ExcerptMaxLen characters) from
// markdown. It is a lightweight stripper, not a markdown parser: it drops code
// fences, heading/quote/list markers, emphasis marks and HTML tags, turns
// links and [[wiki links]] into their text, and collapses whitespace.
func Excerpt(body string) string {
	if r := []rune(body); len(r) > excerptSourceRunes {
		body = string(r[:excerptSourceRunes])
	}

	s := reFence.ReplaceAllString(body, "")
	s = reImage.ReplaceAllString(s, "$1")
	s = reWiki.ReplaceAllStringFunc(s, func(m string) string {
		sub := reWiki.FindStringSubmatch(m)
		if sub[2] != "" {
			return sub[2]
		}
		return sub[1]
	})
	s = reLink.ReplaceAllString(s, "$1")
	s = reHeading.ReplaceAllString(s, "")
	s = reQuote.ReplaceAllString(s, "")
	s = reList.ReplaceAllString(s, "")
	s = reHTML.ReplaceAllString(s, "")
	s = reEmph.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")

	r := []rune(s)
	if len(r) <= ExcerptMaxLen {
		return s
	}
	cut := strings.TrimRightFunc(string(r[:ExcerptMaxLen-1]), unicode.IsSpace)
	return cut + "…"
}
