// Package habr parses vacancies from career.habr.com.
package habr

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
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
	DefaultBaseURL = "https://career.habr.com"
	searchPath     = "/vacancies"

	sourceName = "habr"
)

// Parser fetches vacancies from career.habr.com.
type Parser struct {
	// Query is required unless Qid is set.
	Query string
	// Qid is a qualification id; in the career.habr.com UI "Backend" is qid=3.
	Qid    string
	Type   string
	Remote bool

	// Page is the one-based results page to start from.
	Page int
	// MaxPages limits pagination; <= 0 fetches a single page and stops early on
	// a page with no cards.
	MaxPages int

	BaseURL   string
	UserAgent string
	Client    *http.Client

	ProxyURL string
	// MinInterval zero uses httpx.DefaultMinInterval; negative disables throttling.
	MinInterval time.Duration
	// MaxRetries zero uses httpx.DefaultMaxRetries; negative disables retries.
	MaxRetries int
}

// Fetch returns vacancies matching the configured query, following pagination
// up to MaxPages.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	if strings.TrimSpace(p.Query) == "" && strings.TrimSpace(p.Qid) == "" {
		return nil, fmt.Errorf("habr: search query is required")
	}

	client := p.client()
	start := p.Page
	if start <= 0 {
		start = 1
	}
	pages := p.maxPages()

	seen := make(map[string]bool)
	vacancies := make([]model.Vacancy, 0, pages*20)
	for i := 0; i < pages; i++ {
		body, err := client.Get(ctx, searchPath, p.searchParams(start+i))
		if err != nil {
			return nil, err
		}
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("habr: parse search page: %w", err)
		}

		cards := source.Walk(doc, hasClass("vacancy-card"))
		if len(cards) == 0 {
			break
		}
		for _, card := range cards {
			v := cardToVacancy(card, p.baseURL())
			if v.URL == "" || seen[v.URL] {
				continue
			}
			seen[v.URL] = true
			vacancies = append(vacancies, v)
		}
	}
	return vacancies, nil
}

func (p *Parser) client() *httpx.Client {
	return &httpx.Client{
		BaseURL:     p.baseURL(),
		UserAgent:   source.FirstNonEmpty(p.UserAgent, httpx.BrowserUserAgent),
		ProxyURL:    p.ProxyURL,
		MinInterval: p.MinInterval,
		MaxRetries:  p.MaxRetries,
		HTTPClient:  p.Client,
	}
}

func (p *Parser) baseURL() string {
	return source.FirstNonEmpty(p.BaseURL, DefaultBaseURL)
}

func (p *Parser) maxPages() int {
	if p.MaxPages <= 0 {
		return 1
	}
	return p.MaxPages
}

func (p *Parser) searchParams(page int) url.Values {
	q := url.Values{}
	if s := strings.TrimSpace(p.Query); s != "" {
		q.Set("q", s)
	}
	if s := strings.TrimSpace(p.Qid); s != "" {
		q.Set("qid", s)
	}
	vacancyType := p.Type
	if vacancyType == "" {
		vacancyType = "all"
	}
	q.Set("type", vacancyType)
	if p.Remote {
		q.Set("remote", "true")
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	return q
}

func cardToVacancy(card *html.Node, base string) model.Vacancy {
	v := model.Vacancy{Source: sourceName}

	if link := findClass(card, "vacancy-card__title-link"); link != nil {
		v.Title = text(link)
		v.URL = resolve(base, attr(link, "href"))
	}

	if company := findClass(card, "vacancy-card__company"); company != nil {
		if a := findTag(company, "a"); a != nil {
			v.Company = text(a)
		}
	}

	if salary := findClass(card, "vacancy-card__salary"); salary != nil {
		if amount := findClass(salary, "basic-salary"); amount != nil {
			v.Salary = text(amount)
		} else {
			v.Salary = text(salary)
		}
	}

	if date := findClass(card, "vacancy-card__date"); date != nil {
		if t := findTag(date, "time"); t != nil {
			v.RawDate = attr(t, "datetime")
			v.NormalizedAt = source.ParseTime(v.RawDate)
		}
	}

	if meta := findClass(card, "vacancy-card__meta"); meta != nil {
		var locations []string
		for _, chip := range source.Walk(meta, hasClass("chip-with-icon__text")) {
			label := text(chip)
			switch chipIcon(chip) {
			case "grade":
				v.Experience = label
			case "format":
				v.Schedule = label
			case "placemark":
				if label != "" {
					locations = append(locations, label)
				}
			}
		}
		v.Location = strings.Join(locations, ", ")
	}
	return v
}

// chipIcon reads the icon name from the chip's <use xlink:href="...#name">.
func chipIcon(n *html.Node) string {
	if n == nil || n.Parent == nil {
		return ""
	}
	use := findTag(n.Parent, "use")
	if use == nil {
		return ""
	}
	href := source.FirstNonEmpty(attr(use, "xlink:href"), attr(use, "href"))
	if i := strings.LastIndex(href, "#"); i >= 0 {
		return href[i+1:]
	}
	return href
}

func hasClass(class string) func(*html.Node) bool {
	return func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return false
		}
		for _, c := range strings.Fields(attr(n, "class")) {
			if c == class {
				return true
			}
		}
		return false
	}
}

func findClass(root *html.Node, class string) *html.Node {
	return findWithin(root, hasClass(class))
}

func findTag(root *html.Node, tag string) *html.Node {
	return findWithin(root, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == tag
	})
}

func findWithin(root *html.Node, match func(*html.Node) bool) *html.Node {
	if root == nil {
		return nil
	}
	if root.Type == html.ElementNode && match(root) {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := findWithin(child, match); found != nil {
			return found
		}
	}
	return nil
}

func attr(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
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
	return source.CleanText(b.String())
}

func resolve(base, href string) string {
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
