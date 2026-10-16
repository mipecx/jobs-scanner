package workingnomads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const jobsFixture = `[
  {"url":"https://www.workingnomads.com/job/go/1/","title":"Senior Go Backend","description":"<p>Build &amp; ship <b>Go</b> services</p>","company_name":"Acme","category_name":"Development","tags":"golang,backend,remote","location":"Anywhere","pub_date":"2026-10-15T14:12:21-04:00"},
  {"url":"https://www.workingnomads.com/job/go/2/","title":"Video Creator","description":"<p>Make videos</p>","company_name":"Marker","category_name":"Marketing","tags":"editing,media","location":"USA, Canada or UK only","pub_date":"2026-10-14T10:00:00-04:00"}
]`

func newJobsServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/exposed_jobs/" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		_, _ = w.Write([]byte(jobsFixture))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchMapsJobs(t *testing.T) {
	srv := newJobsServer(t)

	p := &Parser{BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(vacancies) = %d, want 2", len(got))
	}

	first := got[0]
	if first.Title != "Senior Go Backend" || first.Company != "Acme" {
		t.Errorf("title/company = %q / %q", first.Title, first.Company)
	}
	if first.Description != "Build & ship Go services" {
		t.Errorf("Description = %q", first.Description)
	}
	if first.Location != "Anywhere" {
		t.Errorf("Location = %q", first.Location)
	}
	if len(first.Skills) != 3 || first.Skills[0] != "golang" {
		t.Errorf("Skills = %v", first.Skills)
	}
	if want := time.Date(2026, 10, 15, 14, 12, 21, 0, time.FixedZone("", -4*3600)); !first.NormalizedAt.Equal(want) {
		t.Errorf("NormalizedAt = %v, want %v", first.NormalizedAt, want)
	}
	if first.Source != sourceName {
		t.Errorf("Source = %q", first.Source)
	}
}

func TestFetchQueryFilter(t *testing.T) {
	srv := newJobsServer(t)

	// "go" must match by title word, and also by the "golang" tag.
	p := &Parser{Query: "go", BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 1 || got[0].Company != "Acme" {
		t.Fatalf("got %+v, want only the Acme job", got)
	}
}
