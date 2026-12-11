package remotive

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/remote-jobs" || r.URL.Query().Get("search") != "golang" || r.URL.Query().Get("category") != "software-dev" {
			t.Errorf("request = %s", r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"jobs":[
		 {"url":"https://remotive.com/1","title":"Golang Developer","company_name":"Acme","tags":["golang"],"job_type":"full_time","publication_date":"2026-12-09T10:00:00","candidate_required_location":"Europe","salary":"$80k","description":"<p>Go</p>"},
		 {"url":"https://remotive.com/2","title":"Sales Lead","company_name":"Beta","tags":["sales"],"publication_date":"2026-12-09T10:00:00"}]}`))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "golang", Category: "software-dev"}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Company != "Acme" || got[0].Schedule != "remote full time" || got[0].Location != "Europe" || got[0].NormalizedAt.IsZero() {
		t.Fatalf("got %+v", got)
	}
}
