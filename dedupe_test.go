package main

import (
	"strings"
	"testing"

	"jobs_scanner/internal/model"
)

func TestSeen_SameURLAcrossBoards(t *testing.T) {
	s := newSeen()
	if s.dup(model.Vacancy{Title: "Go", URL: "https://www.example.com/jobs/1?utm_source=a"}) {
		t.Fatal("first vacancy reported as a duplicate")
	}
	if !s.dup(model.Vacancy{Title: "Go", URL: "https://example.com/jobs/1/#top"}) {
		t.Error("same job with a different query and fragment was not detected")
	}
	if s.dup(model.Vacancy{Title: "Go", URL: "https://example.com/jobs/2"}) {
		t.Error("a different job was reported as a duplicate")
	}
}

func TestSeen_TelegramRepostWithDifferentLink(t *testing.T) {
	text := "Go Developer — Acme. " + strings.Repeat("Требования: опыт работы с Go и PostgreSQL. ", 4)
	s := newSeen()
	s.dup(model.Vacancy{Title: "Go Developer", Description: text, URL: "https://t.me/go_vacancies/1"})
	if !s.dup(model.Vacancy{Title: "Go Developer", Description: text, URL: "https://t.me/godevjob/99"}) {
		t.Error("a repost in another channel was not detected")
	}
}

func TestSeen_ShortTextsAreNotCompared(t *testing.T) {
	s := newSeen()
	s.dup(model.Vacancy{Title: "Go", Description: "Go dev", URL: "https://a.example/1"})
	if s.dup(model.Vacancy{Title: "Go", Description: "Go dev", URL: "https://b.example/2"}) {
		t.Error("two short, generic texts were treated as the same vacancy")
	}
}

func TestUrlKey(t *testing.T) {
	cases := []struct {
		a, b string
		same bool
	}{
		// Posts told apart only by a query parameter are different.
		{"https://news.ycombinator.com/item?id=1", "https://news.ycombinator.com/item?id=2", false},
		{"https://news.ycombinator.com/item?id=1", "https://news.ycombinator.com/item?id=1", true},
		// Tracking parameters and host decoration do not matter.
		{"https://www.example.com/job/7?utm_source=a&ref=x", "https://example.com/job/7/", true},
		{"https://example.com/job?id=7&utm_medium=m", "https://example.com/job?id=7", true},
	}
	for _, c := range cases {
		if got := urlKey(c.a) == urlKey(c.b); got != c.same {
			t.Errorf("urlKey(%q) == urlKey(%q) = %v, want %v", c.a, c.b, got, c.same)
		}
	}
}
