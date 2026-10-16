package wellfound

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const nextDataFixture = `<!doctype html><html><body>
<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"apolloState":{"data":{
"StartupResult:1":{"__typename":"StartupResult","name":"Acme","highlightedJobListings":[{"__ref":"JobListingSearchResult:11"},{"__ref":"JobListingSearchResult:12"}]},
"JobListingSearchResult:11":{"__typename":"JobListingSearchResult","id":"11","title":"Backend Engineer","slug":"backend-engineer","compensation":"$150k – $200k","locationNames":["Remote"],"jobType":"full-time","liveStartAt":200,"remote":true,"primaryRoleTitle":"Engineering","description":"Build Go services","remoteConfig":{"__typename":"JobListingRemoteConfig","kind":"REMOTE"}},
"JobListingSearchResult:12":{"__typename":"JobListingSearchResult","id":"12","title":"Product Manager","slug":"product-manager","compensation":"","locationNames":["New York City"],"jobType":"full-time","liveStartAt":100,"remote":false,"primaryRoleTitle":"Product","description":"Own the roadmap","remoteConfig":{"__typename":"JobListingRemoteConfig","kind":"ONSITE"}}
}}}}}</script>
</body></html>`

func newPageServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/role/backend-engineer" {
			t.Errorf("path = %q, want /role/backend-engineer", r.URL.Path)
		}
		_, _ = w.Write([]byte(nextDataFixture))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchMapsListings(t *testing.T) {
	srv := newPageServer(t)

	p := &Parser{BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(vacancies) = %d, want 2", len(got))
	}

	// Newest first: id 11 (liveStartAt 200) before id 12 (liveStartAt 100).
	first := got[0]
	if first.Title != "Backend Engineer" || first.Company != "Acme" {
		t.Errorf("title/company = %q / %q", first.Title, first.Company)
	}
	if first.Salary != "$150k – $200k" {
		t.Errorf("Salary = %q", first.Salary)
	}
	if first.Location != "Remote" || first.Schedule != "Remote" {
		t.Errorf("location/schedule = %q / %q", first.Location, first.Schedule)
	}
	if want := "https://wellfound.com/jobs/11-backend-engineer"; first.URL != want {
		t.Errorf("URL = %q, want %q", first.URL, want)
	}
	if first.NormalizedAt.IsZero() {
		t.Error("NormalizedAt is zero")
	}
	if first.Source != sourceName {
		t.Errorf("Source = %q", first.Source)
	}

	if got[1].Company != "Acme" || got[1].Schedule != "ONSITE" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestFetchQueryFilter(t *testing.T) {
	srv := newPageServer(t)

	p := &Parser{Query: "product", BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 1 || got[0].Title != "Product Manager" {
		t.Fatalf("got %+v, want only Product Manager", got)
	}
}

func TestFetchMissingNextData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body>Just a moment...</body></html>`))
	}))
	defer srv.Close()

	p := &Parser{BaseURL: srv.URL, MinInterval: -1}
	if _, err := p.Fetch(context.Background()); err == nil {
		t.Fatal("Fetch() without __NEXT_DATA__: expected error, got nil")
	}
}
