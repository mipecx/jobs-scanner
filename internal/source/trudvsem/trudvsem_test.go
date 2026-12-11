package trudvsem

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const fixture = `{"results":{"vacancies":[
 {"vacancy":{"job-name":"Программист Golang","salary_min":120000,"salary_max":120000,"schedule":"Полный рабочий день","creation-date":"2026-12-01","vac_url":"https://trudvsem.ru/vacancy/card/1","duty":"Разработка на Go, работа удалённо","company":{"name":"ООО Ромашка"},"region":{"name":"Краснодарский край"}}},
 {"vacancy":{"job-name":"Golang разработчик","salary_min":90000,"salary_max":150000,"schedule":"Полный рабочий день","creation-date":"2026-12-02","vac_url":"https://trudvsem.ru/vacancy/card/2","duty":"Работа в офисе","company":{"name":"АО Тест"},"region":{"name":"Москва"}}}
]}}`

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v1/vacancies" || q.Get("text") != "golang" || q.Get("limit") != "100" {
			t.Errorf("request = %s", r.URL.RequestURI())
		}
		if q.Get("offset") == "0" {
			_, _ = w.Write([]byte(fixture))
			return
		}
		_, _ = w.Write([]byte(`{"results":{"vacancies":[]}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetch(t *testing.T) {
	srv := newServer(t)
	p := &Parser{Query: "golang"}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("Fetch() = %d, %v", len(got), err)
	}
	if got[0].Salary != "от 120000 ₽" || got[1].Salary != "90000 – 150000 ₽" || got[0].Company != "ООО Ромашка" || got[0].Location != "Краснодарский край" {
		t.Errorf("vacancies = %+v", got)
	}
	if got[0].Schedule != "удалённо Полный рабочий день" || got[1].Schedule != "Полный рабочий день" {
		t.Errorf("schedules = %q / %q", got[0].Schedule, got[1].Schedule)
	}
}

func TestFetch_RemoteOnly(t *testing.T) {
	srv := newServer(t)
	p := &Parser{Query: "golang", Remote: true}
	p.BaseURL, p.MinInterval = srv.URL, -1
	got, err := p.Fetch(context.Background())
	if err != nil || len(got) != 1 || got[0].Title != "Программист Golang" {
		t.Fatalf("got %+v, %v; want only the remote vacancy", got, err)
	}
}

func TestFetch_RequiresQuery(t *testing.T) {
	if _, err := (&Parser{}).Fetch(context.Background()); err == nil {
		t.Error("Fetch() without a query succeeded")
	}
}
