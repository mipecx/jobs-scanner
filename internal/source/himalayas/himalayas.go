// Package himalayas fetches remote vacancies from himalayas.app.
//
// The public JSON feed has no server-side search, so Query is applied client-side while paging.
package himalayas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"jobs_scanner/internal/httpx"
	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

// Compile-time check that Parser satisfies source.Fetcher.
var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://himalayas.app"
	searchPath     = "/jobs/api/search"
	jobsPath       = "/jobs/api"
	pageSize       = 100

	sourceName = "himalayas"
)

// Parser fetches vacancies from the himalayas.app JSON feed.
type Parser struct {
	Query string
	// MaxPages limits how many cursor pages are fetched. Values <= 0 fetch a single page.
	MaxPages int

	BaseURL   string
	UserAgent string
	Client    *http.Client

	ProxyURL string
	// MinInterval is the minimum delay between requests. Zero uses
	// httpx.DefaultMinInterval; a negative value disables throttling.
	MinInterval time.Duration
	// MaxRetries is how many times transient failures are retried. Zero uses
	// httpx.DefaultMaxRetries; a negative value disables retries.
	MaxRetries int
}

// Fetch returns vacancies from the feed, newest first, filtered by Query.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	client := p.client()
	matcher := source.NewMatcher(p.Query)
	pages := p.maxPages()

	// With a query use the server-side search: the plain feed has no filter, so
	// a rare keyword like "go" matched almost nothing in the newest page.
	search := strings.TrimSpace(p.Query) != ""

	var vacancies []model.Vacancy
	cursor := ""
	for i := 0; i < pages; i++ {
		params := url.Values{}
		path := jobsPath
		if search {
			path = searchPath
			params.Set("q", strings.TrimSpace(p.Query))
			params.Set("page", strconv.Itoa(i+1))
		} else {
			params.Set("limit", strconv.Itoa(pageSize))
			if cursor != "" {
				params.Set("cursor", cursor)
			}
		}

		body, err := client.Get(ctx, path, params)
		if err != nil {
			return nil, err
		}
		var resp response
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("himalayas: decode feed: %w", err)
		}
		if len(resp.Jobs) == 0 {
			break
		}

		for _, j := range resp.Jobs {
			description := source.HTMLToText(j.Description)
			if !search && !source.MatchAny(matcher, j.Title, j.CompanyName, strings.Join(j.Categories, " ")) {
				continue
			}
			vacancies = append(vacancies, j.toVacancy(description))
		}

		if !search {
			if resp.NextCursor == "" {
				break
			}
			cursor = resp.NextCursor
		}
	}
	return vacancies, nil
}

func (p *Parser) client() *httpx.Client {
	return &httpx.Client{
		BaseURL:     source.FirstNonEmpty(p.BaseURL, DefaultBaseURL),
		UserAgent:   source.FirstNonEmpty(p.UserAgent, httpx.BrowserUserAgent),
		Headers:     http.Header{"Accept": []string{"application/json"}},
		ProxyURL:    p.ProxyURL,
		MinInterval: p.MinInterval,
		MaxRetries:  p.MaxRetries,
		HTTPClient:  p.Client,
	}
}

func (p *Parser) maxPages() int {
	if p.MaxPages <= 0 {
		return 1
	}
	return p.MaxPages
}

func (j job) toVacancy(description string) model.Vacancy {
	v := model.Vacancy{
		Title:       source.CleanText(j.Title),
		Company:     source.CleanText(j.CompanyName),
		Salary:      formatSalary(j),
		Location:    source.CleanText(strings.Join(j.LocationRestrictions, ", ")),
		Experience:  source.CleanText(strings.Join(j.Seniority, ", ")),
		URL:         strings.TrimSpace(source.FirstNonEmpty(j.ApplicationLink, j.GUID)),
		Source:      sourceName,
		Description: description,
		RawText:     strings.TrimSpace(j.Description),
		Skills:      j.Categories,
	}
	if description == "" {
		v.Description = source.CleanText(j.Excerpt)
	}
	if j.PubDate > 0 {
		v.NormalizedAt = time.Unix(j.PubDate, 0).UTC()
		v.RawDate = v.NormalizedAt.Format(time.RFC3339)
	}
	return v
}

func formatSalary(j job) string {
	currency := strings.ToUpper(strings.TrimSpace(j.Currency))
	switch {
	case j.MinSalary > 0 && j.MaxSalary > 0:
		return strings.TrimSpace(fmt.Sprintf("%s – %s %s", amount(j.MinSalary), amount(j.MaxSalary), currency))
	case j.MinSalary > 0:
		return strings.TrimSpace(fmt.Sprintf("from %s %s", amount(j.MinSalary), currency))
	case j.MaxSalary > 0:
		return strings.TrimSpace(fmt.Sprintf("up to %s %s", amount(j.MaxSalary), currency))
	default:
		return ""
	}
}

func amount(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

type response struct {
	Jobs       []job  `json:"jobs"`
	NextCursor string `json:"nextCursor"`
	TotalCount int    `json:"totalCount"`
}

type job struct {
	Title                string   `json:"title"`
	CompanyName          string   `json:"companyName"`
	ApplicationLink      string   `json:"applicationLink"`
	GUID                 string   `json:"guid"`
	Description          string   `json:"description"`
	Excerpt              string   `json:"excerpt"`
	EmploymentType       string   `json:"employmentType"`
	LocationRestrictions []string `json:"locationRestrictions"`
	MinSalary            float64  `json:"minSalary"`
	MaxSalary            float64  `json:"maxSalary"`
	Currency             string   `json:"currency"`
	PubDate              int64    `json:"pubDate"`
	Seniority            []string `json:"seniority"`
	Categories           []string `json:"categories"`
}
