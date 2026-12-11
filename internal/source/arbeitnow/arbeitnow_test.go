package arbeitnow

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch_PagesAndFilters(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		if page == "1" {
			_, _ = w.Write([]byte(`{"data":[
			 {"title":"Go Backend Developer","company_name":"Acme","remote":true,"url":"https://arbeitnow.com/1","tags":["Go"],"location":"Berlin","created_at":1796972119,"description":"<p>x</p>"},
			 {"title":"Go Developer (onsite)","company_name":"Beta","remote":false,"url":"https://arbeitnow.com/2","tags":["Go"],"created_at":1796972119},
			 {"title":"Accountant","company_name":"Gamma","remote":true,"url":"https://arbeitnow.com/3","tags":["Finance"],"created_at":1796972119}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "go", Remote: true, MaxPages: 5}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Company != "Acme" || got[0].Schedule != "remote" || got[0].NormalizedAt.IsZero() {
		t.Fatalf("got %+v, want only the remote Go job", got)
	}
	if len(pages) != 2 {
		t.Errorf("pages requested = %v, want 2 (stops at the empty page)", pages)
	}
}
