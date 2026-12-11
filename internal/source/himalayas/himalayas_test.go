package himalayas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const page1 = `{
  "totalCount": 2,
  "nextCursor": "cur-2",
  "jobs": [
    {"title":"Senior Go Engineer","companyName":"Acme","applicationLink":"https://himalayas.app/companies/acme/jobs/go","description":"<p>Go &amp; <b>Kubernetes</b></p>","excerpt":"Go role","locationRestrictions":["United States"],"minSalary":100000,"maxSalary":150000,"currency":"USD","pubDate":1700000000,"seniority":["Senior"],"categories":["Engineering"]}
  ]
}`

const page2 = `{
  "totalCount": 2,
  "nextCursor": "",
  "jobs": [
    {"title":"Product Manager","companyName":"Beta","applicationLink":"https://himalayas.app/companies/beta/jobs/pm","description":"<p>Own the roadmap</p>","locationRestrictions":[],"pubDate":1690000000}
  ]
}`

func newFeedServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/api" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("limit"); got != "100" {
			t.Errorf("limit = %q, want 100", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		if r.URL.Query().Get("cursor") == "cur-2" {
			_, _ = w.Write([]byte(page2))
			return
		}
		_, _ = w.Write([]byte(page1))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchPaginatesAndMaps(t *testing.T) {
	srv := newFeedServer(t)

	p := &Parser{MaxPages: 2, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(vacancies) = %d, want 2", len(got))
	}

	first := got[0]
	if first.Title != "Senior Go Engineer" || first.Company != "Acme" {
		t.Errorf("title/company = %q / %q", first.Title, first.Company)
	}
	if first.Salary != "100000 – 150000 USD" {
		t.Errorf("Salary = %q", first.Salary)
	}
	if first.Location != "United States" || first.Experience != "Senior" {
		t.Errorf("location/experience = %q / %q", first.Location, first.Experience)
	}
	if first.Description != "Go & Kubernetes" {
		t.Errorf("Description = %q", first.Description)
	}
	if len(first.Skills) != 1 || first.Skills[0] != "Engineering" {
		t.Errorf("Skills = %v", first.Skills)
	}
	if want := time.Unix(1700000000, 0).UTC(); !first.NormalizedAt.Equal(want) {
		t.Errorf("NormalizedAt = %v, want %v", first.NormalizedAt, want)
	}
	if first.Source != sourceName {
		t.Errorf("Source = %q", first.Source)
	}
}

func TestFormatSalary(t *testing.T) {
	tests := []struct {
		j    job
		want string
	}{
		{job{MinSalary: 100000, MaxSalary: 150000, Currency: "USD"}, "100000 – 150000 USD"},
		{job{MinSalary: 17.84, MaxSalary: 25.5, Currency: "USD"}, "17.84 – 25.5 USD"},
		{job{MinSalary: 5000, Currency: "eur"}, "from 5000 EUR"},
		{job{}, ""},
	}
	for _, c := range tests {
		if got := formatSalary(c.j); got != c.want {
			t.Errorf("formatSalary(%+v) = %q, want %q", c.j, got, c.want)
		}
	}
}

// With a query the parser uses the server-side search endpoint, pages by number
// and trusts the server's filtering.
func TestFetchQueryUsesSearchEndpoint(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/api/search" {
			t.Errorf("path = %q, want /jobs/api/search", r.URL.Path)
		}
		if got := r.URL.Query().Get("q"); got != "golang" {
			t.Errorf("q = %q, want golang", got)
		}
		pages = append(pages, r.URL.Query().Get("page"))
		if r.URL.Query().Get("page") == "1" {
			_, _ = w.Write([]byte(page1))
			return
		}
		_, _ = w.Write([]byte(`{"jobs":[]}`)) // an empty page ends the loop
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "golang", MaxPages: 5, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 1 || got[0].Title != "Senior Go Engineer" {
		t.Fatalf("got %+v, want the single search result", got)
	}
	if len(pages) != 2 || pages[0] != "1" || pages[1] != "2" {
		t.Errorf("requested pages %v, want [1 2]", pages)
	}
}

func TestFetchWithoutQueryFiltersNothing(t *testing.T) {
	srv := newFeedServer(t)

	p := &Parser{MaxPages: 2, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("Fetch() = %d vacancies, %v; want both jobs", len(got), err)
	}
}
