// Package reddit fetches posts from a subreddit's Atom feed.
//
// Reddit's JSON API is blocked from many datacenter IPs (403), but /r/<sub>/.rss
// is reachable.
package reddit

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"

	"jobs_scanner/internal/httpx"
	"jobs_scanner/internal/model"
	"jobs_scanner/internal/source"
)

var _ source.Fetcher = (*Parser)(nil)

const (
	DefaultBaseURL   = "https://www.reddit.com"
	DefaultSubreddit = "golang"

	sourceName = "reddit"
)

// Parser fetches posts from a subreddit's Atom feed.
type Parser struct {
	// Subreddit is the subreddit name; empty uses DefaultSubreddit.
	Subreddit string
	// Query, when set, keeps only posts matching it (see source.NewMatcher).
	Query string
	// Keywords, when set, keeps only posts whose title contains at least one of
	// them.
	Keywords []string

	BaseURL   string
	UserAgent string
	Client    *http.Client

	ProxyURL string
	// MinInterval zero uses httpx.DefaultMinInterval; negative disables throttling.
	MinInterval time.Duration
	// MaxRetries zero uses httpx.DefaultMaxRetries; negative disables retries.
	MaxRetries int
}

// Fetch returns the posts from the configured subreddit feed.
func (p *Parser) Fetch(ctx context.Context) ([]model.Vacancy, error) {
	sub := strings.TrimSpace(p.Subreddit)
	if sub == "" {
		sub = DefaultSubreddit
	}
	sub = strings.TrimPrefix(sub, "r/")

	body, err := p.client().Get(ctx, "/r/"+sub+"/.rss", nil)
	if err != nil {
		return nil, err
	}
	var feed atom
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("reddit: decode feed: %w", err)
	}

	matcher := source.NewMatcher(p.Query)
	vacancies := make([]model.Vacancy, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		title := source.CleanText(e.Title)
		if title == "" || !hasKeyword(title, p.Keywords) || !matcher(title) {
			continue
		}
		v := model.Vacancy{
			Title:       title,
			URL:         strings.TrimSpace(e.Link.Href),
			Source:      sourceName,
			Description: source.HTMLToText(e.Content),
			RawText:     strings.TrimSpace(e.Content),
			RawDate:     strings.TrimSpace(e.Updated),
		}
		v.NormalizedAt = source.ParseTime(e.Updated)
		vacancies = append(vacancies, v)
	}
	return vacancies, nil
}

func (p *Parser) client() *httpx.Client {
	return &httpx.Client{
		BaseURL:     source.FirstNonEmpty(p.BaseURL, DefaultBaseURL),
		UserAgent:   source.FirstNonEmpty(p.UserAgent, httpx.BrowserUserAgent),
		ProxyURL:    p.ProxyURL,
		MinInterval: p.MinInterval,
		MaxRetries:  p.MaxRetries,
		HTTPClient:  p.Client,
	}
}

func hasKeyword(title string, keywords []string) bool {
	if len(keywords) == 0 {
		return true
	}
	low := strings.ToLower(title)
	for _, k := range keywords {
		if k = strings.ToLower(strings.TrimSpace(k)); k != "" && strings.Contains(low, k) {
			return true
		}
	}
	return false
}

type atom struct {
	Entries []struct {
		Title   string `xml:"title"`
		Updated string `xml:"updated"`
		Content string `xml:"content"`
		Link    struct {
			Href string `xml:"href,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}
