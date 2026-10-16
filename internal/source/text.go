package source

import (
	"html"
	"regexp"
	"strings"
	"time"
)

var (
	htmlTagRe   = regexp.MustCompile(`<[^>]+>`)
	htmlBlockRe = regexp.MustCompile(`(?i)<\s*/?\s*(br|p|li|ul|ol|div|h[1-6]|tr)\s*/?\s*>`)
	htmlBlankRe = regexp.MustCompile(`[ \t]*\n[ \t]*\n[ \t\n]*`)
	htmlSpaceRe = regexp.MustCompile(`[ \t]+`)
	htmlWSRe    = regexp.MustCompile(`\s+`)
)

// CleanText strips HTML tags and entities and collapses whitespace to single
// spaces; it is meant for short, single-line fields like a title.
func CleanText(s string) string {
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.TrimSpace(htmlWSRe.ReplaceAllString(s, " "))
}

// HTMLToText converts an HTML fragment (e.g. a job description) to plain text,
// keeping line breaks around block-level elements.
func HTMLToText(s string) string {
	s = htmlBlockRe.ReplaceAllString(s, "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(htmlSpaceRe.ReplaceAllString(lines[i], " "))
	}
	return strings.TrimSpace(htmlBlankRe.ReplaceAllString(strings.Join(lines, "\n"), "\n"))
}

// Matcher reports whether a text matches a search query; an empty query matches
// everything. Single alphanumeric words match on word boundaries ("go" != "google").
type Matcher func(string) bool

func NewMatcher(query string) Matcher {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(words) == 0 {
		return func(string) bool { return true }
	}
	groups := make([][]*regexp.Regexp, 0, len(words))
	for _, word := range words {
		variants := []string{word}
		// Searching for the language "go" should also find "golang".
		if word == "go" {
			variants = append(variants, "golang")
		}
		group := make([]*regexp.Regexp, 0, len(variants))
		for _, v := range variants {
			group = append(group, compileWord(v))
		}
		groups = append(groups, group)
	}
	return func(s string) bool {
		s = strings.ToLower(s)
		for _, group := range groups {
			if !matchesAny(group, s) {
				return false
			}
		}
		return true
	}
}

func matchesAny(patterns []*regexp.Regexp, s string) bool {
	for _, re := range patterns {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func compileWord(word string) *regexp.Regexp {
	expr := regexp.QuoteMeta(word)
	if isWord(word) {
		expr = `(^|[^a-z0-9])` + expr + `([^a-z0-9]|$)`
	}
	return regexp.MustCompile(expr)
}

func MatchAny(m Matcher, fields ...string) bool {
	for _, f := range fields {
		if m(f) {
			return true
		}
	}
	return false
}

func isWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

var timeLayouts = []string{
	time.RFC3339,
	time.RFC1123Z,
	time.RFC1123,
	time.RFC822Z,
	time.RFC822,
	"2006-01-02T15:04:05-0700",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

// ParseTime parses s using a set of common layouts, returning the zero time when
// none match.
func ParseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
