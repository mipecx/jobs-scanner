package main

import (
	"strings"
	"testing"

	"jobs_scanner/internal/model"
)

func TestSeen_SameURLAcrossBoards(t *testing.T) {
	s := newSeen()
	if s.dup(model.Vacancy{Title: "Go", URL: "https://www.example.com/jobs/1?utm=a"}) {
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
