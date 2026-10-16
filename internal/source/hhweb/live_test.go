package hhweb

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestFetchLive hits the real hh.ru website. It is skipped unless HHWEB_LIVE
// is set, so it never runs in a normal test suite.
//
//	HHWEB_LIVE=1 go test ./internal/source/hhweb/ -run TestFetchLive -v
func TestFetchLive(t *testing.T) {
	if os.Getenv("HHWEB_LIVE") == "" {
		t.Skip("set HHWEB_LIVE=1 to run against hh.ru")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p := &Parser{Query: "golang", Area: []string{"1"}, MaxPages: 2, Detailed: true, MaxRetries: 1}
	vacancies, err := p.Fetch(ctx)
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(vacancies) == 0 {
		t.Fatal("Fetch() returned no vacancies")
	}
	for _, v := range vacancies[:min(3, len(vacancies))] {
		t.Logf("%s | %s | %s | %s | skills=%d desc=%d",
			v.Title, v.Company, v.Salary, v.Location, len(v.Skills), len(v.Description))
		if v.Title == "" || v.URL == "" {
			t.Errorf("vacancy missing title/url: %+v", v)
		}
	}
}
