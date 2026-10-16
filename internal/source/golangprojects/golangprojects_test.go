package golangprojects

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const feedFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <title>Golangprojects.com</title>
  <item>
    <guid>https://www.golangprojects.com/golang-go-job-1-Remote-Backend-Engineer-Acme-remote.html</guid>
    <title>Backend Engineer @ Acme</title>
    <link>https://www.golangprojects.com/golang-go-job-1-Remote-Backend-Engineer-Acme-remote.html</link>
    <description>&lt;p&gt;Great &lt;b&gt;Go&lt;/b&gt; role&lt;/p&gt;</description>
  </item>
  <item>
    <title>Product Designer</title>
    <link>https://www.golangprojects.com/golang-go-job-2-Designer-Beta.html</link>
    <description>Design things</description>
  </item>
</channel></rss>`

func newFeedServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rss.xml" {
			t.Errorf("path = %q, want /rss.xml", r.URL.Path)
		}
		_, _ = w.Write([]byte(feedFixture))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchMapsFeed(t *testing.T) {
	srv := newFeedServer(t)

	p := &Parser{BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(vacancies) = %d, want 2", len(got))
	}

	first := got[0]
	if first.Title != "Backend Engineer" || first.Company != "Acme" {
		t.Errorf("title/company = %q / %q", first.Title, first.Company)
	}
	if first.Description != "Great Go role" {
		t.Errorf("Description = %q", first.Description)
	}
	if want := "https://www.golangprojects.com/golang-go-job-1-Remote-Backend-Engineer-Acme-remote.html"; first.URL != want {
		t.Errorf("URL = %q, want %q", first.URL, want)
	}
	if first.Source != sourceName {
		t.Errorf("Source = %q", first.Source)
	}

	second := got[1]
	if second.Title != "Product Designer" || second.Company != "" {
		t.Errorf("second = %+v", second)
	}
}

func TestFetchQueryFilter(t *testing.T) {
	srv := newFeedServer(t)

	p := &Parser{Query: "backend", BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 1 || got[0].Company != "Acme" {
		t.Fatalf("got %+v, want only the Acme job", got)
	}
}

func TestSplitTitle(t *testing.T) {
	tests := map[string][2]string{
		"Backend Engineer @ Acme": {"Backend Engineer", "Acme"},
		"Just a title":            {"Just a title", ""},
	}
	for in, want := range tests {
		title, company := splitTitle(in)
		if title != want[0] || company != want[1] {
			t.Errorf("splitTitle(%q) = (%q, %q), want (%q, %q)", in, title, company, want[0], want[1])
		}
	}
}
