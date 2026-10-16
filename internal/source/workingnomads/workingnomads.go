// Package workingnomads fetches remote vacancies from workingnomads.com.
//
// The public JSON feed ignores the site's tag filter, so Query is applied client-side.
package workingnomads

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"jobs_scanner/internal/httpx"
	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

// Compile-time check that Parser satisfies source.Fetcher.
var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL = "https://www.workingnomads.com"
	jobsPath       = "/api/exposed_jobs/"

	sourceName = "workingnomads"
)

// Parser fetches vacancies from the workingnomads.com JSON feed.
type Parser struct {
	Query string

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

// Fetch returns the jobs currently exposed by the workingnomads.com feed.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	body, err := p.client().Get(ctx, jobsPath, nil)
	if err != nil {
		return nil, err
	}
	var jobs []job
	if err := json.Unmarshal(body, &jobs); err != nil {
		return nil, fmt.Errorf("workingnomads: decode jobs: %w", err)
	}

	matcher := source.NewMatcher(p.Query)
	vacancies := make([]model.Vacancy, 0, len(jobs))
	for _, j := range jobs {
		description := source.HTMLToText(j.Description)
		if !source.MatchAny(matcher, j.Title, j.Company, j.Category) && !matchTags(j.Tags, p.Query) {
			continue
		}
		v := model.Vacancy{
			Title:       source.CleanText(j.Title),
			Company:     source.CleanText(j.Company),
			Location:    source.CleanText(j.Location),
			URL:         strings.TrimSpace(j.URL),
			Source:      sourceName,
			Description: description,
			RawDate:     strings.TrimSpace(j.PubDate),
			Skills:      splitTags(j.Tags),
		}
		v.NormalizedAt = source.ParseTime(j.PubDate)
		vacancies = append(vacancies, v)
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

func matchTags(tags, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	low := strings.ToLower(tags)
	for _, w := range strings.Fields(q) {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

func splitTags(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	tags := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

type job struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Company     string `json:"company_name"`
	Category    string `json:"category_name"`
	Tags        string `json:"tags"`
	Location    string `json:"location"`
	PubDate     string `json:"pub_date"`
}
