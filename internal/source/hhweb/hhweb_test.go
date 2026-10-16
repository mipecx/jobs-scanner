package hhweb

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

const serpFixture = `<!doctype html>
<html><body>
<div data-qa="vacancy-serp__results">
  <div data-qa="vacancy-serp__vacancy">
    <a data-qa="serp-item__title" href="https://hh.ru/vacancy/111?query=golang&amp;hhtmFrom=vacancy_search_list">
      <span data-qa="serp-item__title-text">Golang&nbsp;Developer</span>
    </a>
    <span data-qa="vacancy-serp__vacancy-work-experience-between3And6">Опыт 3-6 лет</span>
    <span data-qa="vacancy-label-work-schedule-remote">Можно удалённо</span>
    <a data-qa="vacancy-serp__vacancy-employer" href="/employer/1">
      <span data-qa="vacancy-serp__vacancy-employer-text">Ситидрайв</span>
    </a>
    <address><span data-qa="vacancy-serp__vacancy-address">Москва</span></address>
    <div data-qa="vacancy-serp__compensation"><span>250 000 – 350 000 ₽ за месяц, на руки</span></div>
  </div>
  <div data-qa="vacancy-serp__vacancy">
    <a data-qa="serp-item__title" href="/vacancy/222?query=golang">
      <span data-qa="serp-item__title-text">Backend Go</span>
    </a>
    <span data-qa="vacancy-serp__vacancy-employer-text">Ozon</span>
  </div>
</div>
</body></html>`

const vacancyFixture = `<html><body>
<h1 data-qa="vacancy-title">Golang Developer</h1>
<div data-qa="vacancy-company-name">Ситидрайв</div>
<div data-qa="vacancy-salary">от 250 000 ₽ за месяц, на руки</div>
<div data-qa="vacancy-experience">3–6 лет</div>
<div data-qa="vacancy-address-with-map">Москва, Белорусская</div>
<div data-qa="vacancy-description"><p>Первый абзац</p><ul><li>Пункт один</li><li>Пункт два</li></ul></div>
<span data-qa="skills-element">Go</span>
<span data-qa="skills-element">PostgreSQL</span>
</body></html>`

func TestFetchMapsSearchPage(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if q := r.URL.Query().Get("text"); q != "golang" {
			t.Errorf("text = %q, want golang", q)
		}
		if q := r.URL.Query().Get("area"); q != "1" {
			t.Errorf("area = %q, want 1", q)
		}
		if q := r.URL.Query().Get("items_on_page"); q != "20" {
			t.Errorf("items_on_page = %q, want 20", q)
		}
		_, _ = w.Write([]byte(serpFixture))
	}))
	defer srv.Close()

	p := &Parser{Query: "golang", Area: []string{"1"}, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if gotPath != "/search/vacancy" {
		t.Errorf("path = %q, want /search/vacancy", gotPath)
	}
	if len(got) != 2 {
		t.Fatalf("len(vacancies) = %d, want 2", len(got))
	}

	first := got[0]
	if first.Title != "Golang Developer" {
		t.Errorf("Title = %q", first.Title)
	}
	if first.Company != "Ситидрайв" {
		t.Errorf("Company = %q", first.Company)
	}
	if first.Location != "Москва" {
		t.Errorf("Location = %q", first.Location)
	}
	if first.Salary != "250 000 – 350 000 ₽ за месяц, на руки" {
		t.Errorf("Salary = %q", first.Salary)
	}
	if first.Experience != "Опыт 3-6 лет" {
		t.Errorf("Experience = %q", first.Experience)
	}
	if first.Schedule != "Можно удалённо" {
		t.Errorf("Schedule = %q", first.Schedule)
	}
	if first.URL != "https://hh.ru/vacancy/111" {
		t.Errorf("URL = %q, want query string stripped", first.URL)
	}
	if first.Source != sourceName {
		t.Errorf("Source = %q", first.Source)
	}

	// The second card has none of these fields; the finder must not leak the
	// first card's values into it.
	second := got[1]
	if second.Title != "Backend Go" || second.Company != "Ozon" {
		t.Errorf("second card = %+v", second)
	}
	if second.Salary != "" || second.Experience != "" || second.Location != "" {
		t.Errorf("second card leaked fields: %+v", second)
	}
	if want := srv.URL + "/vacancy/222"; second.URL != want {
		t.Errorf("second URL = %q, want relative href resolved against base (%q)", second.URL, want)
	}
}

func TestFetchDetailed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/vacancy", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(serpFixture))
	})
	mux.HandleFunc("/vacancy/111", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(vacancyFixture))
	})
	mux.HandleFunc("/vacancy/222", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(vacancyFixture))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := &Parser{Query: "golang", BaseURL: srv.URL, MinInterval: -1, Detailed: true}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(vacancies) = %d, want 2", len(got))
	}

	v := got[0]
	if v.Salary != "от 250 000 ₽ за месяц, на руки" {
		t.Errorf("Salary = %q, want value from the vacancy page", v.Salary)
	}
	if v.Experience != "3–6 лет" {
		t.Errorf("Experience = %q", v.Experience)
	}
	if v.Description != "Первый абзац\nПункт один\nПункт два" {
		t.Errorf("Description = %q", v.Description)
	}
	if len(v.Skills) != 2 || v.Skills[0] != "Go" || v.Skills[1] != "PostgreSQL" {
		t.Errorf("Skills = %v", v.Skills)
	}
}

func TestFetchRequiresQuery(t *testing.T) {
	p := &Parser{}
	if _, err := p.Fetch(context.Background()); err == nil {
		t.Fatal("Fetch() without query: expected error, got nil")
	}
}

func TestCleanURL(t *testing.T) {
	tests := map[string]string{
		"https://hh.ru/vacancy/1?query=x&hhtmFrom=y": "https://hh.ru/vacancy/1",
		"/vacancy/2?a=b": "https://hh.ru/vacancy/2",
		"":               "",
	}
	for in, want := range tests {
		if got := cleanURL(in, DefaultBaseURL); got != want {
			t.Errorf("cleanURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFetchPaginatesAndDeduplicates(t *testing.T) {
	pages := map[string]string{
		"0": serpWithIDs("111", "222"),
		"1": serpWithIDs("222", "333"), // 222 repeats across pages
		"2": serpWithIDs(),             // empty page stops pagination
	}

	var mu sync.Mutex
	var requested []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		if page == "" {
			page = "0"
		}
		mu.Lock()
		requested = append(requested, page)
		mu.Unlock()
		_, _ = w.Write([]byte(pages[page]))
	}))
	defer srv.Close()

	p := &Parser{Query: "golang", MaxPages: 5, BaseURL: srv.URL, MinInterval: -1}
	got, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	if len(got) != 3 {
		t.Fatalf("len(vacancies) = %d, want 3 unique", len(got))
	}
	wantIDs := []string{"111", "222", "333"}
	for i, id := range wantIDs {
		if want := srv.URL + "/vacancy/" + id; got[i].URL != want {
			t.Errorf("vacancy[%d].URL = %q, want %q", i, got[i].URL, want)
		}
	}
	if fmt.Sprint(requested) != "[0 1 2]" {
		t.Errorf("requested pages = %v, want [0 1 2]", requested)
	}
}

func TestSearchParamsFilters(t *testing.T) {
	var mu sync.Mutex
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.URL.Query()
		mu.Unlock()
		_, _ = w.Write([]byte(serpFixture))
	}))
	defer srv.Close()

	p := &Parser{
		Query:            "golang",
		Area:             []string{"1", "2"},
		Experience:       []string{"between1And3", "noExperience"},
		WorkFormat:       []string{"REMOTE"},
		Employment:       []string{"full"},
		ProfessionalRole: []string{"96"},
		SearchField:      []string{"name"},
		Label:            []string{"accredited_it"},
		Salary:           200000,
		OnlyWithSalary:   true,
		OrderBy:          "publication_time",
		BaseURL:          srv.URL,
		MinInterval:      -1,
	}
	if _, err := p.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	checks := []struct {
		key  string
		want []string
	}{
		{"text", []string{"golang"}},
		{"area", []string{"1", "2"}},
		{"experience", []string{"between1And3", "noExperience"}},
		{"work_format", []string{"REMOTE"}},
		{"employment", []string{"full"}},
		{"professional_role", []string{"96"}},
		{"search_field", []string{"name"}},
		{"label", []string{"accredited_it"}},
		{"salary", []string{"200000"}},
		{"only_with_salary", []string{"true"}},
		{"order_by", []string{"publication_time"}},
	}
	for _, c := range checks {
		if want := strings.Join(c.want, ","); strings.Join(got[c.key], ",") != want {
			t.Errorf("%s = %v, want %v", c.key, got[c.key], c.want)
		}
	}
}

func serpWithIDs(ids ...string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body><div data-qa="vacancy-serp__results">`)
	for _, id := range ids {
		fmt.Fprintf(&b,
			`<div data-qa="vacancy-serp__vacancy"><a data-qa="serp-item__title" href="/vacancy/%s"><span data-qa="serp-item__title-text">Job %s</span></a></div>`,
			id, id)
	}
	b.WriteString(`</div></body></html>`)
	return b.String()
}
