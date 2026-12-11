package getmatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch(t *testing.T) {
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offsets = append(offsets, r.URL.Query().Get("offset"))
		_, _ = w.Write([]byte(`{"meta":{"total":3},"offers":[
		 {"published_at":"2026-12-10T08:00:00","is_active":true,"position":"Go-разработчик","url":"/vacancies/1-go","offer_description":"<p>Go</p>","salary_display_from":300000,"salary_display_to":400000,"salary_currency":"₽","skills_objects":[{"name":"Go"}],"location_items":[{"label":"Россия","format":"remote"}],"company":{"name":"Acme"}},
		 {"published_at":"2026-12-10T08:00:00","is_active":true,"position":"Backend","url":"/vacancies/2","skills_objects":[{"name":"Golang"}],"location_items":[{"label":"Москва","format":"office"}],"company":{"name":"Beta"}},
		 {"published_at":"2026-12-10T08:00:00","is_active":false,"position":"Go closed","url":"/vacancies/3","skills_objects":[{"name":"Go"}],"company":{"name":"Gamma"}}]}`))
	}))
	t.Cleanup(srv.Close)

	p := &Parser{Query: "go", Remote: true}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v, want only the remote Go offer", got)
	}
	v := got[0]
	if v.Salary != "300000 – 400000 ₽" || v.URL != srv.URL+"/vacancies/1-go" || v.Schedule != "удалённо (remote)" || v.Company != "Acme" {
		t.Errorf("vacancy = %+v", v)
	}
	if len(offsets) != 1 {
		t.Errorf("requested offsets %v; total=3 fits one page, so it must stop", offsets)
	}
}
