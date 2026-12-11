package hackernews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tags := r.URL.Query().Get("tags")
		switch {
		case tags == "story,author_whoishiring":
			_, _ = w.Write([]byte(`{"hits":[
			 {"objectID":"200","title":"Ask HN: Who wants to be hired? (December 2026)"},
			 {"objectID":"100","title":"Ask HN: Who is hiring? (December 2026)"}]}`))
		case tags == "comment,story_100":
			_, _ = w.Write([]byte(`{"nbPages":1,"hits":[
			 {"objectID":"1","parent_id":100,"created_at":"2026-12-02T10:00:00Z","comment_text":"Acme | Go Backend Engineer | Remote (EU) | $120k<p>We build payments in Go and Postgres."},
			 {"objectID":"2","parent_id":100,"created_at":"2026-12-02T11:00:00Z","comment_text":"Beta | Designer | NYC onsite<p>Figma."},
			 {"objectID":"3","parent_id":1,"created_at":"2026-12-02T12:00:00Z","comment_text":"Reply: is Go required?"}]}`))
		default:
			t.Errorf("unexpected tags %q", tags)
		}
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "go"}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 vacancy (replies and non-Go posts dropped), got %+v", got)
	}
	v := got[0]
	if v.Company != "Acme" || v.Schedule != "remote" || v.URL != "https://news.ycombinator.com/item?id=1" || v.NormalizedAt.IsZero() {
		t.Errorf("vacancy = %+v", v)
	}
	if !strings.HasPrefix(v.Title, "Acme | Go Backend Engineer") {
		t.Errorf("title = %q", v.Title)
	}
}

func TestToVacancyOnsite(t *testing.T) {
	v := toVacancy("9", "2026-12-02T10:00:00Z", "Gamma | Go Dev | London, onsite\nDetails")
	if v.Schedule != "onsite" || v.Company != "Gamma" {
		t.Errorf("vacancy = %+v", v)
	}
}

func TestToVacancyHybrid(t *testing.T) {
	v := toVacancy("8", "2026-12-02T10:00:00Z", "Delta | Engineer | ONSITE (hybrid: remote most of the week)\nDetails")
	if v.Schedule != "hybrid" {
		t.Errorf("schedule = %q, want hybrid", v.Schedule)
	}
}
