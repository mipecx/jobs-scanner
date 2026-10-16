// Package hhweb scrapes the public hh.ru website (server-rendered HTML). Unlike
// api.hh.ru, which answers 403 from non-Russian IPs, hh.ru is reachable from
// anywhere; fields are anchored on stable data-qa attributes.
package hhweb

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"jobs_scanner/internal/httpx"
	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"

	"golang.org/x/net/html"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://hh.ru"

	// The SSR page ignores larger items_on_page values, so this stays fixed.
	cardsPerPage = 20

	sourceName = "hh"
)

// Parser fetches vacancies by scraping the hh.ru website.
type Parser struct {
	// Query is the search query (e.g. "golang"). Required.
	Query string
	// Area narrows the search to region ids (1 = Moscow, 2 = Saint Petersburg).
	Area []string
	// Experience filters by required experience: noExperience, between1And3,
	// between3And6, moreThan6.
	Experience []string
	// Schedule filters by the legacy schedule ids: remote, fullDay, shift,
	// flexible, flyInFlyOut.
	Schedule []string
	// Employment filters by employment type: full, part, project, volunteer,
	// probation.
	Employment []string
	// WorkFormat filters by the modern work-format ids: ON_SITE, REMOTE, HYBRID.
	WorkFormat []string
	// ProfessionalRole filters by role ids (e.g. 96 = programmer/developer).
	ProfessionalRole []string
	// SearchField restricts where the query is matched: name, company_name,
	// description.
	SearchField []string
	// Label filters by vacancy labels (e.g. accredited_it, low_performance).
	Label []string
	// Salary is the minimum salary in rubles; zero disables the filter.
	Salary         int
	OnlyWithSalary bool
	// OrderBy sets the sort order: relevance (default), publication_time,
	// salary_desc, salary_asc.
	OrderBy string

	// Page is the zero-based results page to start from.
	Page int
	// MaxPages limits pagination; values <= 0 fetch a single page.
	MaxPages int

	// Detailed follows each vacancy link and fills Description, Skills and the
	// full salary/address. It costs one request per card.
	Detailed bool

	// BaseURL, UserAgent and Client are optional overrides, mostly for tests.
	BaseURL   string
	UserAgent string
	Client    *http.Client

	// ProxyURL routes requests through a proxy (usually unnecessary: the
	// website is not geo-blocked). See httpx.Client.
	ProxyURL string
	// MinInterval is the minimum delay between requests; zero uses
	// httpx.DefaultMinInterval, a negative value disables throttling.
	MinInterval time.Duration
	// MaxRetries is how many times transient failures are retried; zero uses
	// httpx.DefaultMaxRetries, a negative value disables retries.
	MaxRetries int
}

func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	if strings.TrimSpace(p.Query) == "" {
		return nil, fmt.Errorf("hhweb: search query is required")
	}

	client := p.client()
	pages := p.maxPages()
	seen := make(map[string]bool)
	vacancies := make([]model.Vacancy, 0, pages*cardsPerPage)

	for i := 0; i < pages; i++ {
		page := p.Page + i
		body, err := client.Get(ctx, "/search/vacancy", p.searchParams(page))
		if err != nil {
			return nil, err
		}

		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("hhweb: parse search page: %w", err)
		}

		cards := source.Walk(doc, isCard)
		if len(cards) == 0 {
			break
		}
		for _, card := range cards {
			v := cardToVacancy(card, p.baseURL())
			if v.URL == "" || seen[v.URL] {
				continue
			}
			seen[v.URL] = true
			if p.Detailed {
				if err := p.enrich(ctx, client, &v); err != nil {
					return nil, err
				}
			}
			vacancies = append(vacancies, v)
		}
	}
	return vacancies, nil
}

func (p *Parser) client() *httpx.Client {
	return &httpx.Client{
		BaseURL:     p.baseURL(),
		UserAgent:   p.UserAgent,
		ProxyURL:    p.ProxyURL,
		MinInterval: p.MinInterval,
		MaxRetries:  p.MaxRetries,
		HTTPClient:  p.Client,
	}
}

func (p *Parser) baseURL() string {
	if p.BaseURL != "" {
		return p.BaseURL
	}
	return DefaultBaseURL
}

func (p *Parser) searchParams(page int) url.Values {
	q := url.Values{}
	q.Set("text", p.Query)
	addAll(q, "area", p.Area)
	addAll(q, "experience", p.Experience)
	addAll(q, "schedule", p.Schedule)
	addAll(q, "employment", p.Employment)
	addAll(q, "work_format", p.WorkFormat)
	addAll(q, "professional_role", p.ProfessionalRole)
	addAll(q, "search_field", p.SearchField)
	addAll(q, "label", p.Label)
	if p.Salary > 0 {
		q.Set("salary", strconv.Itoa(p.Salary))
	}
	if p.OnlyWithSalary {
		q.Set("only_with_salary", "true")
	}
	if p.OrderBy != "" {
		q.Set("order_by", p.OrderBy)
	}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	q.Set("items_on_page", strconv.Itoa(cardsPerPage))
	return q
}

// addAll appends every non-empty value under key (hh.ru ORs repeated params).
func addAll(q url.Values, key string, values []string) {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			q.Add(key, v)
		}
	}
}

func (p *Parser) maxPages() int {
	if p.MaxPages <= 0 {
		return 1
	}
	return p.MaxPages
}

func (p *Parser) enrich(ctx context.Context, client *httpx.Client, v *model.Vacancy) error {
	path, err := vacancyPath(v.URL)
	if err != nil || path == "" {
		return err
	}
	body, err := client.Get(ctx, path, nil)
	if err != nil {
		return err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("hhweb: parse vacancy page: %w", err)
	}

	setFromQA(&v.Title, doc, "vacancy-title")
	setFromQA(&v.Company, doc, "vacancy-company-name")
	setFromQA(&v.Salary, doc, "vacancy-salary")
	setFromQA(&v.Experience, doc, "vacancy-experience")
	setFromQA(&v.Location, doc, "vacancy-address-with-map")
	if n := findQA(doc, "vacancy-description"); n != nil {
		v.Description = blockText(n)
	}

	v.Skills = v.Skills[:0]
	for _, n := range source.Walk(doc, hasQA("skills-element")) {
		if s := text(n); s != "" {
			v.Skills = append(v.Skills, s)
		}
	}
	return nil
}

func setFromQA(dst *string, root *html.Node, qa string) {
	if n := findQA(root, qa); n != nil {
		if s := text(n); s != "" {
			*dst = s
		}
	}
}

func isCard(n *html.Node) bool {
	return hasQA("vacancy-serp__vacancy")(n)
}

func cardToVacancy(card *html.Node, base string) model.Vacancy {
	v := model.Vacancy{Source: sourceName}

	title := findQA(card, "serp-item__title-text")
	if title == nil {
		title = findQA(card, "serp-item__title")
	}
	v.Title = text(title)

	if link := findQA(card, "serp-item__title"); link != nil {
		v.URL = cleanURL(attr(link, "href"), base)
	}

	if n := findQA(card, "vacancy-serp__vacancy-employer-text"); n != nil {
		v.Company = text(n)
	}

	setFromQA(&v.Location, card, "vacancy-serp__vacancy-address")
	setFromQA(&v.Salary, card, "vacancy-serp__compensation")
	setFromQA(&v.Schedule, card, "vacancy-label-work-schedule-remote")

	if n := findByPrefix(card, "vacancy-serp__vacancy-work-experience-"); n != nil {
		v.Experience = text(n)
	}
	return v
}

func hasQA(qa string) func(*html.Node) bool {
	return func(n *html.Node) bool {
		return n.Type == html.ElementNode && attr(n, "data-qa") == qa
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// findQA returns the first descendant of root matching the data-qa value,
// staying inside root's subtree.
func findQA(root *html.Node, qa string) *html.Node {
	return find(root, func(n *html.Node) bool { return attr(n, "data-qa") == qa })
}

func findByPrefix(root *html.Node, prefix string) *html.Node {
	return find(root, func(n *html.Node) bool { return strings.HasPrefix(attr(n, "data-qa"), prefix) })
}

func find(root *html.Node, match func(*html.Node) bool) *html.Node {
	if root == nil {
		return nil
	}
	if root.Type == html.ElementNode && match(root) {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := find(child, match); found != nil {
			return found
		}
	}
	return nil
}

func text(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return collapseSpaces(b.String())
}

var blockTags = map[string]bool{
	"p": true, "div": true, "li": true, "ul": true, "ol": true, "br": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

func blockText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			return
		}
		block := x.Type == html.ElementNode && blockTags[x.Data]
		if block {
			b.WriteString("\n")
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if block {
			b.WriteString("\n")
		}
	}
	walk(n)

	lines := strings.Split(b.String(), "\n")
	for i, line := range lines {
		lines[i] = collapseSpaces(line)
	}
	return strings.TrimSpace(blankLineRe.ReplaceAllString(strings.Join(lines, "\n"), "\n"))
}

var (
	blankLineRe = regexp.MustCompile(`\n{2,}`)
	spaceRe     = regexp.MustCompile(`[ \t\r\f]+`)
)

func collapseSpaces(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func cleanURL(href, base string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	ref, err := url.Parse(href)
	if err != nil {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ref.String()
	}
	u := b.ResolveReference(ref)
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func vacancyPath(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("hhweb: parse vacancy url: %w", err)
	}
	return u.Path, nil
}
