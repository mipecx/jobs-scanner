package reddit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const atomFixture = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>r/golang</title>
  <entry>
    <title>[HIRING] Senior Go developer</title>
    <updated>2026-10-16T19:03:00+00:00</updated>
    <link href="https://www.reddit.com/r/golang/comments/1/hiring/"/>
    <content type="html">&lt;p&gt;We are hiring&lt;/p&gt;</content>
  </entry>
  <entry>
    <title>Why is Go so fast?</title>
    <updated>2026-10-15T10:00:00+00:00</updated>
    <link href="https://www.reddit.com/r/golang/comments/2/why/"/>
    <content type="html">&lt;p&gt;A discussion&lt;/p&gt;</content>
  </entry>
</feed>`

func newFeedServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/r/golang/.rss" {
			t.Errorf("path = %q, want /r/golang/.rss", r.URL.Path)
		}
		_, _ = w.Write([]byte(atomFixture))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchMapsEntries(t *testing.T) {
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
	if first.Title != "[HIRING] Senior Go developer" {
		t.Errorf("Title = %q", first.Title)
	}
	if want := "https://www.reddit.com/r/golang/comments/1/hiring/"; first.URL != want {
		t.Errorf("URL = %q, want %q", first.URL, want)
	}
	if first.Description != "We are hiring" {
		t.Errorf("Description = %q", first.Description)
	}
	if first.NormalizedAt.IsZero() {
		t.Error("NormalizedAt is zero")
	}
	if first.Source != sourceName {
		t.Errorf("Source = %q", first.Source)
	}
}

func TestFetchKeywordFilter(t *testing.T) {
	srv := newFeedServer(t)

	p := &Parser{Keywords: []string{"hiring"}, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 1 || got[0].Title != "[HIRING] Senior Go developer" {
		t.Fatalf("got %+v, want only the hiring post", got)
	}
}

func TestFetchSubredditOverride(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/r/rust/.rss" {
			t.Errorf("path = %q, want /r/rust/.rss", r.URL.Path)
		}
		_, _ = w.Write([]byte(atomFixture))
	}))
	defer srv.Close()

	p := &Parser{Subreddit: "r/rust", BaseURL: srv.URL, MinInterval: -1}
	if _, err := p.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
}
