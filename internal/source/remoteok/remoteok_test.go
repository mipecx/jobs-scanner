package remoteok

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const fixture = `[
 {"legal":"https://remoteok.com/legal"},
 {"position":"Senior Go Engineer","company":"Acme","location":"Worldwide","tags":["go","backend"],"salary_min":120000,"salary_max":160000,"date":"2026-12-10T08:01:04+00:00","url":"https://remoteOK.com/remote-jobs/1","description":"<p>Build <b>services</b></p>"},
 {"position":"Social Media Manager","company":"Beta","tags":["marketing"],"date":"2026-12-10T08:01:04+00:00","url":"https://remoteOK.com/remote-jobs/2"}
]`

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(fixture))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "go"}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d vacancies, want 1 (the legal notice and non-Go job are skipped)", len(got))
	}
	v := got[0]
	if v.Title != "Senior Go Engineer" || v.Salary != "$120000 – $160000" || v.Schedule != "remote" || v.Description != "Build services" || v.NormalizedAt.IsZero() {
		t.Errorf("vacancy = %+v", v)
	}
}
