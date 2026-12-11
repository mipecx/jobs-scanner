package rssfeed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs.xml" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>T</title>
		<item><title>Go Backend Engineer at Acme</title><link>https://x.test/1</link>
		 <description>&lt;p&gt;Remote Go services&lt;/p&gt;</description><pubDate>Thu, 10 Dec 2026 10:00:00 +0000</pubDate><category>golang</category></item>
		<item><title>Sales Rep at Beta</title><link>https://x.test/2</link><description>calls</description></item>
		</channel></rss>`))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{URLs: []string{srv.URL + "/jobs.xml"}, Query: "go"}
	p.MinInterval = -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	v := got[0]
	if v.Title != "Go Backend Engineer" || v.Company != "Acme" || v.Schedule != "remote" || v.NormalizedAt.IsZero() {
		t.Errorf("vacancy = %+v", v)
	}
}

func TestFetchBadURL(t *testing.T) {
	p := &Parser{URLs: []string{"not a url"}}
	p.MinInterval = -1
	if _, err := p.Fetch(context.Background()); err == nil {
		t.Fatal("expected an error when every feed fails")
	}
}
