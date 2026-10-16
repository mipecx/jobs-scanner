package output

import (
	"encoding/json"
	"testing"
	"time"

	"jobs_scanner/internal/model"
)

func TestNewOmitsZeroTime(t *testing.T) {
	rec := New(model.Vacancy{Title: "Go Dev", URL: "https://x/1", Source: "hh"})
	if rec.PublishedAt != "" {
		t.Errorf("PublishedAt = %q, want empty", rec.PublishedAt)
	}
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if _, ok := got["published_at"]; ok {
		t.Errorf("published_at should be omitted for a zero time: %s", b)
	}
}

func TestNewFormatsTime(t *testing.T) {
	when := time.Date(2026, 10, 15, 14, 12, 21, 0, time.UTC)
	rec := New(model.Vacancy{Title: "Go Dev", URL: "https://x/1", Source: "wellfound", NormalizedAt: when})
	if rec.PublishedAt != "2026-10-15T14:12:21Z" {
		t.Errorf("PublishedAt = %q", rec.PublishedAt)
	}
}

func TestNewCarriesFields(t *testing.T) {
	rec := New(model.Vacancy{
		Title: "Go Dev", Company: "Acme", Salary: "100", Location: "Remote",
		Experience: "Junior", Schedule: "Remote", URL: "https://x/1", Source: "hh",
		Skills: []string{"go", "sql"}, Description: "desc", RawText: "raw",
	})
	if rec.Company != "Acme" || rec.Salary != "100" || rec.Location != "Remote" {
		t.Errorf("record = %+v", rec)
	}
	if len(rec.Skills) != 2 || rec.Skills[0] != "go" {
		t.Errorf("Skills = %v", rec.Skills)
	}
	if rec.Description != "desc" || rec.RawText != "raw" {
		t.Errorf("desc/raw = %q / %q", rec.Description, rec.RawText)
	}
}
