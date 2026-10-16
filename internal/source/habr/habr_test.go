package habr

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const cardFixture = `<div class="vacancy-card">
  <div class="vacancy-card__date"><time class="basic-date" datetime="2026-10-14T14:27:12+03:00">14 октября</time></div>
  <div class="vacancy-card__company"><a class="link-comp" href="/companies/acme">Acme</a></div>
  <div class="vacancy-card__title"><a class="vacancy-card__title-link" href="/vacancies/123?foo=bar">Junior Go Developer</a></div>
  <div class="vacancy-card__salary"><div class="basic-salary">от 75 000 ₽</div></div>
  <div class="vacancy-card__meta"><div class="vacancy-meta">
    <div class="basic-chip"><div class="chip-with-icon__icon"><svg><use xlink:href="/images/icons-sprite.svg#grade"></use></svg></div><div class="chip-with-icon__text">Junior</div></div>
    <div class="basic-chip"><div class="chip-with-icon__icon"><svg><use xlink:href="/images/icons-sprite.svg#format"></use></svg></div><div class="chip-with-icon__text">Можно удалённо</div></div>
    <div class="basic-chip"><div class="chip-with-icon__icon"><svg><use xlink:href="/images/icons-sprite.svg#placemark"></use></svg></div><div class="chip-with-icon__text">Москва</div></div>
  </div></div>
</div>`

func pageWithCards(cards string) string {
	return `<!doctype html><html><body><div class="section">` + cards + `</div></body></html>`
}

func TestFetchMapsCard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vacancies" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(pageWithCards(cardFixture)))
	}))
	defer srv.Close()

	p := &Parser{Query: "Backend Go", Qid: "3", BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(vacancies) = %d, want 1", len(got))
	}

	v := got[0]
	if v.Title != "Junior Go Developer" {
		t.Errorf("Title = %q", v.Title)
	}
	if v.Company != "Acme" {
		t.Errorf("Company = %q", v.Company)
	}
	if v.Salary != "от 75 000 ₽" {
		t.Errorf("Salary = %q", v.Salary)
	}
	if v.Experience != "Junior" {
		t.Errorf("Experience = %q", v.Experience)
	}
	if v.Schedule != "Можно удалённо" {
		t.Errorf("Schedule = %q", v.Schedule)
	}
	if v.Location != "Москва" {
		t.Errorf("Location = %q", v.Location)
	}
	if want := srv.URL + "/vacancies/123"; v.URL != want {
		t.Errorf("URL = %q, want %q", v.URL, want)
	}
	if v.RawDate != "2026-10-14T14:27:12+03:00" || v.NormalizedAt.IsZero() {
		t.Errorf("date = %q / %v", v.RawDate, v.NormalizedAt)
	}
	if v.Source != sourceName {
		t.Errorf("Source = %q", v.Source)
	}
}

func TestFetchRequiresQuery(t *testing.T) {
	p := &Parser{}
	if _, err := p.Fetch(context.Background()); err == nil {
		t.Fatal("Fetch() without query: expected error, got nil")
	}
}

func TestFetchPaginatesAndDeduplicates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "", "1":
			_, _ = w.Write([]byte(pageWithCards(cardID("1") + cardID("2"))))
		case "2":
			_, _ = w.Write([]byte(pageWithCards(cardID("2") + cardID("3"))))
		default:
			_, _ = w.Write([]byte(pageWithCards("")))
		}
	}))
	defer srv.Close()

	p := &Parser{Query: "go", MaxPages: 5, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len(vacancies) = %d, want 3 unique", len(got))
	}
	for i, id := range []string{"1", "2", "3"} {
		if want := fmt.Sprintf("%s/vacancies/%s", srv.URL, id); got[i].URL != want {
			t.Errorf("vacancy[%d].URL = %q, want %q", i, got[i].URL, want)
		}
	}
}

func TestSearchParams(t *testing.T) {
	var gotQuery map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(pageWithCards(cardFixture)))
	}))
	defer srv.Close()

	p := &Parser{Query: "Backend Go", Qid: "3", Type: "all", Remote: true, Page: 2, BaseURL: srv.URL, MinInterval: -1}
	if _, err := p.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	checks := map[string]string{"q": "Backend Go", "qid": "3", "type": "all", "remote": "true", "page": "2"}
	for key, want := range checks {
		if got := strings.Join(gotQuery[key], ","); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func cardID(id string) string {
	return fmt.Sprintf(`<div class="vacancy-card"><div class="vacancy-card__title"><a class="vacancy-card__title-link" href="/vacancies/%s">Job %s</a></div></div>`, id, id)
}
