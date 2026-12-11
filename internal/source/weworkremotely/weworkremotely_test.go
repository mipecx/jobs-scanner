package weworkremotely

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const feed = `<?xml version="1.0"?><rss version="2.0"><channel>
<item><title>Acme: Senior Go Engineer</title><region>Anywhere in the World</region><skills>Go, Kubernetes</skills><type>Full-Time</type>
<description>&lt;p&gt;Build things&lt;/p&gt;</description><pubDate>Thu, 10 Dec 2026 09:00:00 +0000</pubDate><link>https://weworkremotely.com/remote-jobs/acme-go</link></item>
<item><title>Beta: Rails Developer</title><skills>Ruby</skills><pubDate>Thu, 10 Dec 2026 09:00:00 +0000</pubDate><link>https://weworkremotely.com/remote-jobs/beta-rails</link></item>
</channel></rss>`

func TestFetch_ReadsEveryCategoryAndSurvivesOneFailing(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/categories/broken.rss" {
			http.Error(w, "boom", http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(feed))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "go", Categories: []string{"broken", "backend"}}
	p.BaseURL, p.MinInterval, p.MaxRetries = srv.URL, -1, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v, want success: one feed works", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d vacancies, want 1", len(got))
	}
	v := got[0]
	if v.Title != "Senior Go Engineer" || v.Company != "Acme" || v.Location != "Anywhere in the World" || v.Description != "Build things" || len(v.Skills) != 2 {
		t.Errorf("vacancy = %+v", v)
	}
}

func TestSplitTitle(t *testing.T) {
	if c, ti := splitTitle("Acme: Go Engineer: Platform"); c != "Acme" || ti != "Go Engineer: Platform" {
		t.Errorf("got %q, %q", c, ti)
	}
	if c, ti := splitTitle("No company here"); c != "" || ti != "No company here" {
		t.Errorf("got %q, %q", c, ti)
	}
}
