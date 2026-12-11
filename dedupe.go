package main

import (
	"net/url"
	"strings"
	"unicode"

	"jobs_scanner/internal/model"
)

// seen detects the same vacancy arriving twice: through different boards, or
// as a repost in several Telegram channels.
type seen struct {
	urls     map[string]bool
	contents map[string]bool
}

func newSeen() *seen {
	return &seen{urls: map[string]bool{}, contents: map[string]bool{}}
}

// dup reports whether v was seen before and remembers it otherwise.
func (s *seen) dup(v model.Vacancy) bool {
	u, c := urlKey(v.URL), contentKey(v)
	if (u != "" && s.urls[u]) || (c != "" && s.contents[c]) {
		return true
	}
	if u != "" {
		s.urls[u] = true
	}
	if c != "" {
		s.contents[c] = true
	}
	return false
}

func urlKey(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Host, "www.")) + strings.TrimRight(u.Path, "/")
}

// contentKey fingerprints the start of the text, so a repost with a different
// link still matches. Texts shorter than 80 letters are too generic to compare.
func contentKey(v model.Vacancy) string {
	text := v.Description
	if text == "" {
		text = v.Title + v.Company
	}
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			if b.Len() >= 240 { // bytes; about 120 Cyrillic letters
				break
			}
		}
	}
	if len([]rune(b.String())) < 80 {
		return ""
	}
	return b.String()
}
